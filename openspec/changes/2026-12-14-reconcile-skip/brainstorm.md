## Design Summary

DDO's delivery model is **authoritative drift correction**: every reconcile re-applies every resource in each render via `SSAApplier.Apply` with `client.ForceOwnership` ([`applier.go` L70](../../../internal/deliver/applier.go)), so any field DDO owns is force-reclaimed on the next reconcile (~10 min / event-driven). During a production incident an operator may need to manually patch a managed resource (bump a `Deployment` image, change `replicas`) and have that change **stick** until the real fix lands in source. Today there is no supported way: the manual edit is silently reverted on the next reconcile.

A naive "filter the resource out of the render" does **not** work — prune is status-inventory-diff based ([`controller.go` prune ~L638](../../../internal/controller/dualdeploymentoperator_controller.go)), so a resource present in `status.{seed,shoot}Resources` but absent from the current render is treated as an orphan and **deleted**. That is a data-loss footgun.

The feature deliberately **inverts** DDO's core "always correct drift" guarantee for selected resources, so it must coordinate **three interception points** together (handling only one breaks it):

1. **Apply** — a skipped resource must NOT reach `SSAApplier.Apply` (otherwise `ForceOwnership` reverts the hotfix).
2. **Prune** — a skipped identity must still count as "present this cycle". Correct model: **partition each render into `managed` + `skipped`, apply only `managed`, prune against `managed ∪ skipped-identities`**.
3. **Status inventory** — a skipped resource must stay in `status.{seed,shoot}Resources`, surfaced as a distinct `Skipped` health so the divergence is never silent.

The skip marker is a **live-object annotation** discovered by a GET on the apply path. `SSAApplier.Get` already exists and is already called inside `Apply` (read-back) and `Delete`, so the live-GET infrastructure the ticket flagged as "DDO does not do today" is in fact available — the partition step reuses it.

## Alternatives Considered

### Trigger: live-object annotation (chosen) vs. CR spec selector list

- **Annotation on the live object** (`dual-deployment-operator.cc.sap/skip-reconcile: "true"`): matches the "touch the one object mid-incident, don't edit the CR" use case. Industry precedent: Argo CD (`argocd.argoproj.io/sync-options: Prune=false`, `Prune=false`/`IgnoreExtraneous` per-object) and Flux (`kustomize.toolkit.fluxcd.io/reconcile: disabled` per-object annotation). The marker travels with the object, so an operator with access to the hotfixed resource does not need write access to the DDO CR. **Chosen.**
- **CR spec selector list**: a `spec.skipReconcile[]` selector list on the DDO CR. Centralized and declarative, but requires editing the CR mid-incident (slower, needs CR RBAC), and the existing `Selector` type (`kind`/`name`/`origin`) is under-specified for unique identity (no namespace/group). Rejected as the primary trigger; may be revisited as a declarative long-term complement (non-goal here).

### Granularity: whole-resource (chosen) vs. field-level ignore

- **Whole-resource skip** (chosen): the skipped resource is excluded from apply entirely; no field on it is reconciled. Simple, predictable, covers the incident use case (hotfix any field).
- **Field-level ignore**: ignore only selected fields (e.g. `spec.replicas`) while still reconciling the rest. Requires relinquishing SSA field ownership for exactly those fields — substantially harder and error-prone. Out of scope.

### Ownership while skipped: keep owned-by + SSA (chosen) vs. fully disown

- **Keep owned-by label + SSA field ownership** (chosen): the skipped resource keeps its `OwnedByLabel` and DDO's field-manager ownership. Un-skip is clean — removing the marker resumes `SSAApplier.Apply` and drift-correction immediately, with no ownership re-acquisition. The resource stays in inventory and is never pruned.
- **Fully disown** (drop the owned-by label / field ownership): makes the resource genuinely unmanaged, but un-skip must re-acquire ownership (SSA conflict risk) and the resource could be mistaken for an orphan. Rejected.

### CR-deletion of a skipped resource: delete (chosen) vs. orphan

- **Delete (full teardown)** (chosen): skip is a **drift-correction** exemption, not a **lifecycle** exemption. On CR delete, `reconcileDelete` tears down skipped resources exactly like managed ones. No orphans left behind; teardown semantics stay simple and predictable.
- **Orphan (retain on CR delete)**: would protect the manual hotfix even through teardown, but leaves resources behind that require manual cleanup and muddies the owned-by contract. Rejected.

### Expiry: indefinite / manual un-skip (chosen) vs. TTL auto-expiry

- **Indefinite, manual un-skip** (chosen): skip persists until the operator removes the annotation. Simple; the "silently diverging forever" risk is mitigated by the mandatory observability signal (`Skipped` health + Ready condition), so skip is never invisible.
- **TTL auto-expiry** (`skip-reconcile-until: <timestamp>`): DDO auto-resumes after expiry. Safer against forgotten skips, but adds timestamp parsing, timer-based requeue, and clock-skew handling. Deferred as a possible follow-up.

## Agreed Approach

**Annotation-triggered, whole-resource, keep-ownership, delete-on-teardown, Skipped-health + Ready-condition, indefinite.**

Key mechanics:
- **Partition before apply/sort.** For each render, GET each manifest's live object (reusing `SSAApplier.Get`) and partition into `managed` (no skip annotation live) and `skipped` (annotation `= "true"` live). Only `managed` is sorted and passed to `applyAll`.
- **Apply suppression.** Skipped manifests never reach `SSAApplier.Apply`, so `ForceOwnership` never runs on them and the hotfix survives.
- **Prune against `managed ∪ skipped-identities`.** The prune "current" set is the union of applied-managed identities and skipped identities, so a skipped resource is counted "present this cycle" and is never an orphan.
- **Status inventory + Skipped health.** Each skipped resource gets a `ResourceStatus` with a new `HealthState` value `Skipped` recorded in `status.{seed,shoot}Resources`. The Ready condition reflects skip with a dedicated reason so the operator sees the exemption.
- **Un-skip.** Removing the annotation moves the resource back into `managed` on the next reconcile; normal SSA drift-correction resumes with no ownership change (owned-by + field ownership were retained).
- **CR delete.** `reconcileDelete` is unchanged in intent: it tears down all inventory entries, including skipped ones.

## Key Decisions

- **Trigger = live-object annotation** `dual-deployment-operator.cc.sap/skip-reconcile: "true"`. Confirmed with user. (Argo CD / Flux precedent.)
- **Granularity = whole-resource.** No field-level ignore. Confirmed with user.
- **Ownership = keep owned-by label + SSA field ownership** for clean un-skip. Confirmed with user.
- **CR delete = delete skipped resources** (skip is drift-exemption, not lifecycle-exemption). Confirmed with user.
- **Observability = new `HealthState` "Skipped" + Ready-condition reason** (`ResourcesSkipped`) **+ a `Normal`/`ReconcileSkipped` Event**. No Prometheus metric in this change. Confirmed with user.
- **Expiry = indefinite, manual un-skip only.** No TTL. Mitigated by the Skipped health signal. Confirmed with user.
- **Reuse `SSAApplier.Get`** for the apply-path live lookup — the GET infra already exists; no new applier method required for discovery.
- **Cross-cutting capability.** Touches `reconcile-loop` (partition/prune/status) and `resource-delivery` (apply-suppression contract) + `crd-types` (new HealthState). New change, not a transformation add-on, not retrofitted into completed phases.

## Open Questions

- [x] Does the annotation live-lookup add a GET per manifest on the apply path that DDO does not do today? — **Resolved:** `SSAApplier.Apply` already issues a read-back GET and `Delete` issues a pre-GET, so per-object GET on the delivery path is already the cost profile. The partition GET is folded into (or mirrors) that existing lookup; net new API load is bounded and matches the existing per-object pattern.
- [x] Is a missing live object (NotFound) "skipped" or "managed"? — **Resolved (design):** NotFound ⇒ not skipped ⇒ **managed** (the object must be created/applied normally; you cannot annotate an object that does not exist). Only a live object whose annotation equals `"true"` is skipped.
- [x] Does un-skip need any ownership re-acquisition? — **Resolved:** No. Ownership (owned-by label + SSA field manager) is retained throughout skip, so removing the annotation resumes SSA cleanly with no conflict.

_All brainstorm open questions resolved during the design phase._
