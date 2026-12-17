<!--
SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
SPDX-License-Identifier: Apache-2.0
-->

## ADDED Requirements

### Requirement: Skip-reconcile annotation marks a resource as drift-exempt

A managed resource SHALL be treated as **skipped** (drift-exempt) for a reconcile cycle when its **live** cluster object carries the annotation `dual-deployment-operator.cc.sap/skip-reconcile` with the exact value `"true"`. Any other value, an absent annotation, or a live object that does not exist (`NotFound`) SHALL mean the resource is **not** skipped (managed as normal). The marker is read from the live object on the target cluster, never from the rendered manifest — the operator sets it by annotating the object mid-incident, not by editing the DDO CR.

Skip is **whole-resource**: a skipped resource is exempt from reconciliation in full; no field on it is reconciled. There is no field-level ignore.

#### Scenario: Annotation value "true" marks a resource skipped

- **WHEN** a render contains a resource whose live cluster object has `metadata.annotations["dual-deployment-operator.cc.sap/skip-reconcile"] == "true"`
- **THEN** that resource is classified as skipped for the cycle

#### Scenario: Absent or non-"true" annotation means managed

- **WHEN** a render's live object has no skip annotation, or the annotation value is anything other than the string `"true"` (e.g. `"false"`, `"1"`, empty)
- **THEN** the resource is classified as managed and reconciled normally

#### Scenario: NotFound live object is managed, not skipped

- **WHEN** a render contains a resource that does not yet exist on the target cluster (`GET` returns `NotFound`)
- **THEN** the resource is classified as managed and applied (created) normally
- **AND** it is NOT classified as skipped

### Requirement: Render partition into managed and skipped before apply

Before sorting and applying either render, the reconciler SHALL partition the render's manifests into a **managed** set and a **skipped** set by reading each manifest's live object (reusing the delivery layer's existing live GET) and testing the skip annotation. Only the managed set SHALL be sorted by the fixed intra-render kind priority and passed to the apply step. The reconciler SHALL additionally compute the **skipped identities** — the version-independent `group/kind/namespace/name` keys of the skipped manifests — for use by prune and status.

#### Scenario: Only managed manifests are applied

- **WHEN** a render is partitioned into managed and skipped sets
- **THEN** only the managed manifests are sorted and passed to the apply step
- **AND** the skipped manifests are not applied

#### Scenario: Skipped identities are computed for prune and status

- **WHEN** a render contains one or more skipped resources
- **THEN** the reconciler records their `group/kind/namespace/name` identity keys as the skipped-identity set for the cycle

### Requirement: Skipped resources are not applied (hotfix survives)

A skipped resource SHALL NOT reach `SSAApplier.Apply`. Because apply with `client.ForceOwnership` never runs on a skipped resource, any manual edit to a DDO-owned field SHALL survive repeated reconciles for as long as the skip annotation remains `"true"`.

#### Scenario: Manual hotfix to a DDO-owned field survives repeated reconciles

- **WHEN** an operator manually edits a DDO-owned field of a resource (e.g. a `Deployment` image or `replicas`) and annotates the live object `skip-reconcile: "true"`
- **THEN** across repeated reconciles the manual edit is NOT reverted
- **AND** `SSAApplier.Apply` is never called for that resource while it is skipped

### Requirement: Skipped resources are never pruned

Prune SHALL treat a skipped resource as **present this cycle**: the prune "current" set for a render SHALL be the union of the applied-managed identities and the skipped identities (`managed ∪ skipped`). A skipped resource SHALL therefore never appear in the prune diff (`previous − current`) and SHALL never be deleted while skipped, even though it was not applied this cycle.

#### Scenario: Skipped resource removed from the managed-applied set is not pruned

- **WHEN** a resource was applied in a previous cycle, is now annotated `skip-reconcile: "true"`, and is therefore absent from the managed-applied set this cycle
- **THEN** its identity is included in the prune "current" set via the skipped-identity union
- **AND** it is NOT pruned or deleted

#### Scenario: A genuinely removed resource is still pruned alongside a skipped one

- **WHEN** one resource leaves the render entirely (not skipped) and another is skipped
- **THEN** the removed resource is pruned
- **AND** the skipped resource is retained

### Requirement: Skipped resources stay in status with Skipped health

Each skipped resource SHALL be recorded in `status.seedResources` / `status.shootResources` with `Health` set to the `Skipped` health state and a message indicating it was exempted by the skip annotation. A skipped resource's status entry SHALL NOT be dropped, and its prior `LastApplied` timestamp SHALL be preserved (apply did not run this cycle).

#### Scenario: Skipped resource appears in status as Skipped

- **WHEN** a resource is skipped during a reconcile
- **THEN** it appears in the render's `status.*Resources` with `health: Skipped`
- **AND** a message indicating the skip annotation exempted it

### Requirement: Ready condition surfaces skip without masking failures

When any resource is skipped and no resource is `Degraded`, the `Ready` condition SHALL be `False` with reason `ResourcesSkipped`, so the CR is never reported `Ready` while drift-correction is suspended for any resource. `Degraded` SHALL outrank `Skipped`: if any resource is `Degraded`, the Ready condition reason SHALL remain `ResourcesDegraded` so a real failure is never masked by an exemption. The precedence SHALL be: any `Degraded` → `ResourcesDegraded`; else any `Skipped` → `ResourcesSkipped`; else any `Progressing` → `Progressing`; else `True`.

#### Scenario: Ready is False with ResourcesSkipped when a resource is skipped

- **WHEN** at least one resource is skipped and none is `Degraded`
- **THEN** the `Ready` condition is `False` with reason `ResourcesSkipped`

#### Scenario: Degraded outranks Skipped

- **WHEN** at least one resource is `Degraded` and at least one other is skipped
- **THEN** the `Ready` condition is `False` with reason `ResourcesDegraded`

### Requirement: Skip emits a Kubernetes Event

When one or more resources are skipped during a reconcile, the reconciler SHALL emit a Kubernetes Event on the CR via the event recorder with type `Normal` and reason `ReconcileSkipped`, naming the skipped resource(s), so the exemption is visible in `kubectl describe` independently of the status subresource. The Event SHALL be emitted when the recorder is configured (`r.Recorder != nil`), consistent with the controller's existing event-emission pattern.

#### Scenario: ReconcileSkipped event is emitted for a skipped resource

- **WHEN** at least one resource is skipped during a reconcile and an event recorder is configured
- **THEN** a `Normal` Event with reason `ReconcileSkipped` is recorded on the CR
- **AND** the event note identifies the skipped resource (kind/namespace/name)

### Requirement: Removing the skip annotation resumes reconciliation cleanly

When the skip annotation is removed (or changed away from `"true"`), the resource SHALL be classified as managed on the next reconcile and reconciled normally via `SSAApplier.Apply`. Because the owned-by label and SSA field ownership are retained throughout the skip, resumption SHALL require no ownership re-acquisition and SHALL NOT produce an SSA conflict; drift-correction SHALL resume and the resource's prior divergence from source SHALL be corrected.

#### Scenario: Un-skip resumes SSA drift-correction

- **WHEN** an operator removes the `skip-reconcile` annotation from a previously-skipped resource
- **THEN** on the next reconcile the resource is applied via `SSAApplier.Apply`
- **AND** any field diverging from source is corrected
- **AND** no SSA ownership conflict occurs

### Requirement: CR deletion deletes skipped resources

On CR deletion, teardown SHALL delete skipped resources exactly like managed resources. Skip is a drift-correction exemption, not a lifecycle exemption. The owned-by label retained during skip SHALL keep each skipped resource a valid target of the owned-by-guarded delete.

#### Scenario: Skipped resource is deleted on CR teardown

- **WHEN** a CR with a skipped resource is deleted
- **THEN** `reconcileDelete` deletes the skipped resource from its target cluster
- **AND** no skipped resource is left orphaned by teardown
