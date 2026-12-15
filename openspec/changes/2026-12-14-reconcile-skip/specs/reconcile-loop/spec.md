<!--
SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
SPDX-License-Identifier: Apache-2.0
-->

## MODIFIED Requirements

### Requirement: Two-render reconcile pipeline

The reconciler SHALL, on each reconcile of a `DualDeploymentOperator`, build the source renderer from `spec.source`, render it twice (seed mode using the CR's own namespace; shoot mode using `spec.shootNamespace`), apply the declared transformations to each render independently in declaration order, **partition each render into a managed set and a skipped set** (a manifest is skipped when its live cluster object carries `dual-deployment-operator.cc.sap/skip-reconcile: "true"`, per the reconcile-skip capability; otherwise — including when the live object does not exist — it is managed), sort the **managed** set of each render by the fixed intra-render kind priority, and then deliver the managed set to its target cluster. The reconciler SHALL record the skipped identities (`group/kind/namespace/name`) of each render for use by prune and status. A failure in source construction, rendering, or transformation SHALL be fatal to the reconcile and set a `Ready=False` condition with a reason identifying the failing stage. A missing shoot-access Secret is likewise fatal (`ShootClientFailed`); however, a shoot-access Secret that exists but whose token/CA are not yet populated is NOT fatal — it is a benign progressing state (see the "Shoot credentials not yet ready" requirement).

#### Scenario: Seed and shoot rendered with mode-specific namespace

- **WHEN** a CR is reconciled
- **THEN** the source is rendered once in seed mode with the CR's `metadata.namespace`
- **AND** rendered once in shoot mode with `spec.shootNamespace`

#### Scenario: Transformations applied per render in declaration order

- **WHEN** `spec.transformations` is non-empty
- **THEN** each transformation is applied to the seed render and the shoot render independently, in declaration order

#### Scenario: Render or transform failure is fatal and surfaced

- **WHEN** source construction, a render, or a transformation fails, or the shoot-access Secret is missing
- **THEN** the reconcile stops before delivery of the affected render
- **AND** sets `Ready=False` with a reason identifying the stage (e.g. `InvalidSource`, `SeedRenderFailed`, `ShootRenderFailed`, `InvalidTransformation`, `ShootClientFailed`)
- **AND** requeues

#### Scenario: Managed and skipped sets are partitioned before apply

- **WHEN** a render contains both normally-managed resources and resources whose live object is annotated `skip-reconcile: "true"`
- **THEN** only the managed resources are sorted and applied
- **AND** the skipped resources' identities are recorded for prune and status

### Requirement: Prune resources that leave a render

After applying each render, the reconciler SHALL prune orphans: it SHALL diff the previous applied-set (recorded in `status.seedResources` / `status.shootResources`) against the new render using a version-independent identity key `group/kind/namespace/name`, and delete resources present before but absent now, on that render's own target client. **The prune "current" set SHALL be the union of the applied-managed identities and the skipped identities (`managed ∪ skipped`) — a skipped resource counts as present this cycle and SHALL NEVER appear in the prune diff or be deleted while skipped**, even though it was not applied. Within each render the orphans SHALL be deleted in reverse of the fixed intra-render kind priority; across the two renders the prune SHALL process them in the reverse of `spec.applyOrder`. A `CustomResourceDefinition` orphan SHALL NOT be deleted while `spec.retentionPolicy.crds` is `Retain`.

All prior prune invariants (prune before every status write; apply-vs-skip determines prune-vs-preserve; failed-prune retained-and-retried; degraded-path prune-error aggregation) remain in force and are unchanged; the skipped-identity union composes with them by only ever *adding* identities to the "present this cycle" set, never removing an orphan that was a genuine removal.

#### Scenario: Non-CRD orphan is pruned

- **WHEN** a resource recorded in the previous applied-set is absent from the new render and is not a CustomResourceDefinition
- **THEN** it is deleted from its target cluster

#### Scenario: CRD orphan is retained under Retain policy

- **WHEN** a CustomResourceDefinition recorded in the previous applied-set is absent from the new render and `spec.retentionPolicy.crds` is `Retain`
- **THEN** it is not deleted

#### Scenario: CRD orphan is deleted under Delete policy

- **WHEN** the same CRD orphan occurs and `spec.retentionPolicy.crds` is `Delete`
- **THEN** it is deleted

#### Scenario: Identity match ignores API version

- **WHEN** a resource's API version changes between reconciles (e.g. `v1beta1` to `v1`) but its group, kind, namespace, and name are unchanged
- **THEN** it is treated as the same resource and not pruned as an orphan

#### Scenario: Failed prune self-heals

- **WHEN** a prune delete fails for an orphan
- **THEN** the orphan remains recorded in status
- **AND** deletion is retried on the next reconcile

#### Scenario: ShootFirst degraded shoot render prunes its orphan the same cycle

- **WHEN** a CR with `spec.applyOrder: ShootFirst` (or unset) is reconciled, the shoot render both removes a previously-applied resource and contains a degraded resource (triggering the degraded-shoot early return)
- **THEN** the removed shoot resource is pruned (deleted from the shoot cluster) in that same reconcile, before status is written
- **AND** the removed resource is absent from `status.shootResources` because it was deleted, not because status was trimmed before prune
- **AND** the `Ready` condition reason reflects the degraded resource (`ResourcesDegraded` or `ShootApplyFailed`), not a prune error

#### Scenario: Skipped render is preserved verbatim, not pruned

- **WHEN** a render is not applied this cycle (shoot deferred on `WaitingForShootCredentials`, or shoot client unbuildable, or the seed render is deferred under `ShootFirst` on those paths)
- **THEN** that render's prune does NOT run
- **AND** its prior inventory (`status.seedResources` / `status.shootResources` as read at the top of the reconcile) is written back verbatim, never emptied or trimmed

#### Scenario: Addition is unaffected by prune ordering

- **WHEN** a render only adds a resource (no previously-applied resource leaves the render)
- **THEN** the prune set is empty and prune deletes nothing

#### Scenario: Skip-exempt resource is not pruned

- **WHEN** a resource applied in a previous cycle is now annotated `skip-reconcile: "true"` and is therefore absent from the managed-applied set this cycle
- **THEN** its identity is included in the prune "current" set via the skipped-identity union
- **AND** it is NOT pruned or deleted

#### Scenario: Genuine removal is still pruned when another resource is skip-exempt

- **WHEN** one resource leaves the render entirely (not annotated) and another is annotated `skip-reconcile: "true"` in the same render
- **THEN** the removed (not-annotated) resource is pruned
- **AND** the skip-exempt resource is retained

### Requirement: Status population and Ready condition

After apply and prune, the reconciler SHALL populate `status.seedResources`, `status.shootResources`, a `LastReconcile` timestamp, and a `Ready` condition aggregated from all per-resource health. Each skip-exempt resource SHALL be recorded in the render's `status.*Resources` with `Health: Skipped`, a message naming the skip annotation, and its prior `LastApplied` timestamp preserved (apply did not run for it this cycle).

The `Ready` aggregation SHALL follow this precedence: `False`/`ResourcesDegraded` when any resource is `Degraded`; else `False`/`ResourcesSkipped` when any resource is `Skipped`; else `False`/`Progressing` when any is `Progressing`; else `True` when all are `Healthy`. `Degraded` outranks `Skipped` so a real failure is never masked by an exemption, and a CR is never reported `Ready` while drift-correction is suspended for any resource.

**Every status write reflects post-prune inventory for renders applied this cycle and preserved prior inventory for renders deferred this cycle.** The reconciler SHALL NOT write a render's inventory to status before that render's prune has run in the same reconcile (see the prune requirement). On any early-return path (degraded shoot, waiting for credentials, unbuildable client), the status write SHALL either reflect the post-prune inventory of a render applied this cycle, or preserve verbatim the prior inventory of a render not applied this cycle. In particular, an early-return path SHALL NOT persist an empty or current-render-only inventory for a render that was not applied.

#### Scenario: Ready is True when all resources healthy

- **WHEN** every applied resource across both renders reports `Healthy` and none is skip-exempt
- **THEN** the CR's `Ready` condition is `True`

#### Scenario: Ready is False when any resource degraded

- **WHEN** at least one applied resource reports `Degraded`
- **THEN** the CR's `Ready` condition is `False` with reason `ResourcesDegraded`

#### Scenario: Status records the applied set for the next prune

- **WHEN** a reconcile completes apply and prune
- **THEN** `status.seedResources` and `status.shootResources` reflect the resources of the render just applied plus any skip-exempt resources
- **AND** `status.lastReconcile` is set to the reconcile time

#### Scenario: Deferred seed inventory is preserved on ShootFirst benign-wait paths

- **WHEN** a CR with `spec.applyOrder: ShootFirst` (or unset) is reconciled and the shoot render is deferred (`WaitingForShootCredentials`) or its client is unbuildable, so the seed render is not applied this cycle
- **THEN** `status.seedResources` is written back verbatim from the prior applied-set (as read at the top of the reconcile)
- **AND** it is NOT emptied or replaced with a current-render-only list

#### Scenario: Early-return status write never trims before prune

- **WHEN** any early-return path writes status for a render that was applied this cycle
- **THEN** that render's prune has already run before the status write
- **AND** `status` reflects the post-prune applied-set, so a resource removed from the render is deleted this cycle rather than dropped from the applied-set

#### Scenario: Ready is False with ResourcesSkipped when a resource is skip-exempt

- **WHEN** at least one resource is skip-exempt and none is `Degraded`
- **THEN** the CR's `Ready` condition is `False` with reason `ResourcesSkipped`

#### Scenario: Degraded outranks Skipped in the Ready aggregation

- **WHEN** at least one resource is `Degraded` and at least one other is skip-exempt
- **THEN** the CR's `Ready` condition is `False` with reason `ResourcesDegraded`

#### Scenario: Skip-exempt resource is recorded in status as Skipped

- **WHEN** a resource is skip-exempt during a reconcile
- **THEN** it appears in the render's `status.*Resources` with `health: Skipped`
- **AND** its prior `lastApplied` timestamp is preserved
