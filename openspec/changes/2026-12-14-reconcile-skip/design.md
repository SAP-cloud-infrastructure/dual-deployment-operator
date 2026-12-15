## Context

DDO renders a source twice (seed + shoot), SSA-applies each render to its target cluster with `client.ForceOwnership`, then prunes orphans (status-inventory diff). Every field DDO owns is force-reclaimed every reconcile. There is no supported way for an operator to pin a manual hotfix to a managed resource during a production incident — the edit is reverted on the next reconcile (~10 min / event-driven), and removing the resource from the render instead causes prune to delete it as an orphan.

Relevant code:
- [`internal/controller/dualdeploymentoperator_controller.go`](../../../internal/controller/dualdeploymentoperator_controller.go) — Reconcile apply (~L184–270), prune (~L638–680), status write (~L284–289), `reconcileDelete` (~L300–409), `applyAll` (~L451).
- [`internal/deliver/applier.go`](../../../internal/deliver/applier.go) — `SSAApplier.Apply` with unconditional `client.ForceOwnership` (L70); `SSAApplier.Get` (L106) already provides a live read.
- [`api/v1alpha1/dualdeploymentoperator_types.go`](../../../api/v1alpha1/dualdeploymentoperator_types.go) — `HealthState` (L197, enum L196) and `ResourceStatus` (L183).

Constraints: the operator's delivery/reconcile flow must be preserved for all non-skipped resources; TDD is mandatory (RED test reproducing hotfix-revert before the fix); contributions must not decrease coverage.

## Goals / Non-Goals

**Goals:**
- Let an operator mark a live resource with `dual-deployment-operator.cc.sap/skip-reconcile: "true"` so DDO neither re-applies (SSA/drift-corrects) nor prunes it.
- Coordinate the three interception points so skip is safe: apply-suppression, prune-against-`managed ∪ skipped`, and status-inventory preservation with a `Skipped` health.
- Make skip **visible**: a new `HealthState` `Skipped` + a Ready-condition reason + a Kubernetes Event so skipped drift is never silent.
- Guarantee clean un-skip: removing the annotation resumes SSA drift-correction with no ownership re-acquisition.
- Define and test CR-deletion behavior for skipped resources explicitly (they are deleted, like managed resources).
- Prove the invariants with unit + envtest coverage (hotfix survives repeated reconcile; skipped not pruned; un-skip resumes SSA; CR-delete removes skipped).

**Non-Goals:**
- Field-level ignore (requires SSA field-ownership relinquishment) — whole-resource skip only.
- CR-spec selector-list trigger — annotation is the sole trigger this change.
- TTL / auto-expiry of the skip marker — manual un-skip only.
- Fully disowning skipped resources (dropping owned-by / field ownership).
- Orphaning skipped resources on CR delete.
- Prometheus metric for skip (observability is Skipped health + Ready condition + Event; no new metric).

## Capabilities

**New Capabilities:**
- `reconcile-skip` — the drift-exemption capability: the annotation contract, render partition (`managed` + `skipped`), apply-suppression, prune-against-union, status-inventory preservation with `Skipped` health, Ready-condition surfacing, un-skip resumption, and CR-deletion semantics for skipped resources.

**Modified Capabilities:**
- `reconcile-loop` — the apply/prune/status contract gains the partition step and the `managed ∪ skipped` prune set; the status-write requirement gains the `Skipped` health and Ready-condition reason.
- `resource-delivery` — the apply contract gains the rule that a skipped manifest SHALL NOT reach `SSAApplier.Apply`.
- `crd-types` — `HealthState` enum gains `Skipped`.

## Decisions

**Decision: Trigger is a live-object annotation**
- Chosen: `dual-deployment-operator.cc.sap/skip-reconcile: "true"` on the live target object, discovered by a GET on the apply path. Any other value (or absence) means not-skipped. A NotFound live object is **managed** (apply/create normally).
- Reason: Matches the "touch the one object mid-incident, don't edit the CR" use case; precedent in Argo CD (`Prune=false` sync-option) and Flux (`reconcile: disabled`). The marker travels with the object and needs no CR write access.
- Alternatives: CR-spec selector list (rejected — requires CR edit mid-incident; existing `Selector` lacks namespace/group for unique identity).

**Decision: Whole-resource granularity**
- Chosen: a skipped resource is excluded from apply in full; no field on it is reconciled.
- Reason: Simple, predictable, covers the incident use case. Field-level needs SSA ownership relinquishment — out of scope.

**Decision: Keep owned-by label + SSA field ownership while skipped**
- Chosen: the skipped resource retains its `OwnedByLabel` and DDO field-manager ownership. It is NOT re-applied, but its ownership markers are untouched because apply is simply skipped (the object is not GET-mutated).
- Reason: Un-skip is clean — removing the annotation resumes `SSAApplier.Apply` with no ownership re-acquisition and no SSA conflict. The retained owned-by label also keeps the resource a valid prune/teardown target.

**Decision: Partition each render into managed + skipped before apply/sort**
- Chosen: For each render, GET each manifest's live object (reusing `SSAApplier.Get`) and classify: live annotation `== "true"` ⇒ `skipped`; otherwise (including NotFound) ⇒ `managed`. Sort and `applyAll` only `managed`. Build `skippedIdentities` (the `group/kind/namespace/name` keys of skipped manifests) for prune.
- Reason: A single classification pass feeds all three interception points. Reusing the existing per-object GET keeps the API-load profile the same as today's apply read-back / delete pre-GET.
- Alternatives: classify from the render alone (impossible — the marker is on the live object, not the manifest); a separate `List` per cluster (heavier, and the owned-by List is a deferred non-goal).

**Decision: Prune against `managed ∪ skipped-identities`**
- Chosen: the prune "current" set is the union of the applied-managed identities and the skipped identities. A skipped resource is therefore counted "present this cycle" and never diffed as an orphan.
- Reason: Prune is `prev − current` → delete. Omitting skipped identities from `current` would delete the very resource the operator is protecting. This is the single most important safety rule of the feature.

**Decision: Skipped resources stay in status with a new `Skipped` HealthState**
- Chosen: add `HealthSkipped HealthState = "Skipped"` to the enum. Each skipped resource is recorded in `status.{seed,shoot}Resources` with `Health: Skipped` and a message naming the annotation. The `Ready` condition gains reason `ResourcesSkipped` (status `False`) when any resource is skipped and none is `Degraded`. A Kubernetes **Event** (`Normal`, reason `ReconcileSkipped`) is emitted via the existing `r.Recorder` naming each skipped resource, so the exemption is visible in `kubectl describe ddo` as well as in status.
- Reason: Skip must never be silent. A dedicated health + condition reason + event makes the exemption observable via `kubectl get ddo` / `describe` without a new Prometheus metric.
- Ready-condition precedence (extends the existing aggregation): `Degraded` (any) → `False`/`ResourcesDegraded`; else `Skipped` (any) → `False`/`ResourcesSkipped`; else `Progressing` (any) → `False`/`Progressing`; else `True`. `Degraded` outranks `Skipped` so a real failure is never masked by an exemption.

**Decision: CR delete tears down skipped resources**
- Chosen: `reconcileDelete` deletes skipped resources exactly like managed ones. Skip is a drift-correction exemption, not a lifecycle exemption.
- Reason: Keeps teardown predictable and leaves no orphans. The owned-by label (retained during skip) makes the skipped resource a valid delete target under the existing owned-by delete guard (`applier.go` L94).

**Decision: Indefinite skip, manual un-skip**
- Chosen: skip persists until the annotation is removed. No TTL.
- Reason: Simple; the Skipped health + Ready condition prevent a forgotten skip from being invisible. TTL deferred as a follow-up.

**Decision: RED test first**
- Chosen: add a failing envtest that applies a resource, annotates it skip, mutates a DDO-owned field, reconciles repeatedly, and asserts the mutation survives and the resource is not pruned — before implementing the partition.
- Reason: TDD enforcement (AGENTS.md); locks the hotfix-survival and no-prune invariants against regression.

## Risks / Trade-offs

- [A skipped resource silently diverges from source indefinitely] → Mitigated by the mandatory `Skipped` health + `ResourcesSkipped` Ready condition: the CR is never `Ready` while anything is skipped, so monitoring on `Ready` surfaces it. TTL auto-expiry deferred as follow-up.
- [Per-manifest live GET for the partition adds API load on the apply path] → Bounded: `SSAApplier.Apply` already does a read-back GET and `Delete` a pre-GET, so per-object GET is the existing cost profile; the partition GET mirrors it rather than introducing a new List.
- [Prune incorrectly deletes a skipped resource] → Prevented by making `current = managed ∪ skipped-identities`; covered by an explicit envtest asserting a skipped resource removed from the managed-applied set is NOT pruned.
- [Un-skip leaves the resource in a half-owned state] → Prevented by retaining owned-by + field ownership throughout skip; un-skip is a pure resume of `applyAll`. Covered by an un-skip envtest asserting SSA drift-correction resumes.
- [`Degraded` masked by `Skipped` in the Ready condition] → Prevented by the precedence order (`Degraded` outranks `Skipped`).
- [A resource annotated skip but absent from the render] → It is not in the render, so it is neither applied nor part of `skipped-identities`; it falls to prune as before. The feature only exempts resources that ARE in the render (the hotfix use case); this is intentional and documented.

## Migration Plan

- CRD schema change: `HealthState` enum gains `Skipped` (additive; `+kubebuilder:validation:Enum` regenerated). No change to `spec`. No data migration — existing status entries keep their current health values.
- Rollout: pure additive controller logic + one enum value; ship in the normal release. No backfill (operator not live in production).
- Rollback: revert the commit; the enum value disappears and partition logic is removed. Any status entry written as `Skipped` would fail enum validation on an older CRD — acceptable because rollback implies no skipped resources are expected; document clearing skip annotations before a downgrade.

## Open Questions

_All resolved during brainstorm/design:_
- Trigger / granularity / ownership / deletion / observability / expiry — all settled with the user (see Decisions).
- NotFound live object classification — **managed** (apply normally).
- Un-skip ownership re-acquisition — **not needed** (ownership retained).

_No outstanding questions._
