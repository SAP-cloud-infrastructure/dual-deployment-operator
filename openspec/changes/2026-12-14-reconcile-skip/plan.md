# Reconcile-Skip (Drift Exemption) — Implementation Plan

> **For agentic workers:** Implement this plan task-by-task (TDD: RED test before each fix). Steps use checkbox (`- [ ]`) syntax for tracking. Trailing `- [ ]` marks task-group completion — check it off AFTER all steps complete.

**Goal:** Let an operator annotate a live resource `dual-deployment-operator.cc.sap/skip-reconcile: "true"` so DDO neither re-applies (SSA/drift-corrects) nor prunes it, while keeping it tracked in status with a `Skipped` health and a `ResourcesSkipped` Ready-condition reason. Removing the annotation resumes normal reconciliation cleanly; CR deletion still deletes skipped resources.

**Architecture:** Three coordinated interception points in `Reconcile` ([`internal/controller/dualdeploymentoperator_controller.go`](../../../internal/controller/dualdeploymentoperator_controller.go)):
1. **Partition** — before `SortForApply`/`applyAll`, classify each render's manifests into `managed` + `skipped` by GET-ing the live object (reuse `SSAApplier.Get`) and testing the annotation; only `managed` is applied.
2. **Prune** — the prune "current" set becomes `managed ∪ skipped-identities` so a skipped resource is never an orphan.
3. **Status** — skipped resources are written to `status.*Resources` with `Health: Skipped`; the Ready aggregation gains a `ResourcesSkipped` reason ranked below `Degraded`.

Supporting change: `HealthState` enum gains `Skipped` ([`api/v1alpha1/dualdeploymentoperator_types.go`](../../../api/v1alpha1/dualdeploymentoperator_types.go)); the skip classification helper lives in `internal/deliver` (or `internal/manifest`) next to the annotation-stripping / owned-by helpers.

**Tech Stack:** Go, controller-runtime, Ginkgo/Gomega BDD, envtest. Test: `KUBEBUILDER_ASSETS=$(setup-envtest use 1.36 -p path) go test ./... ` (or `make test`). Lint: `make run-golangci-lint`. Regenerate CRD: `make manifests`.

---

## Task 1: Add `Skipped` to the HealthState enum + annotation constant

**Files:**
- Modify: `api/v1alpha1/dualdeploymentoperator_types.go` (HealthState enum + kubebuilder marker)
- Modify/Add: the package holding delivery annotation constants (e.g. `internal/manifest`) — add `SkipReconcileAnnotation` and its sentinel value.

- [ ] **Step 1: Add the enum value and marker**

Add `HealthSkipped HealthState = "Skipped"` to the `const` block and extend the marker to `+kubebuilder:validation:Enum=Healthy;Progressing;Degraded;Unknown;Skipped`.

- [ ] **Step 2: Add the annotation constant**

```go
// SkipReconcileAnnotation, when set to "true" on a live target object, exempts
// that resource from reconciliation: DDO does not re-apply (SSA) or prune it.
const SkipReconcileAnnotation = "dual-deployment-operator.cc.sap/skip-reconcile"
const SkipReconcileValue      = "true"
```

- [ ] **Step 3: Regenerate manifests + deepcopy**

Run: `make manifests generate`
Expected: the CRD's `status.{seed,shoot}Resources[].health` enum now lists `Skipped`; no deepcopy changes (enum is a scalar).

- [ ] **Step 4: Build + commit**

```bash
go build ./...
git add api/ config/crd/ internal/manifest/
git commit -m "feat(api): add Skipped HealthState + skip-reconcile annotation constant"
```

- [ ] Task 1 complete

---

## Task 2: Skip-classification helper (unit-tested, pure)

**Files:**
- Add: `internal/deliver/skip.go` (or `internal/manifest/skip.go`) — `IsSkipped(live *unstructured.Unstructured) bool`
- Add: `internal/deliver/skip_test.go` — table-driven unit tests

The classifier is pure and trivially unit-testable (no cluster): it returns `true` iff the live object is non-nil and `annotations[SkipReconcileAnnotation] == "true"`. A `nil` live object (NotFound) returns `false` (managed).

- [ ] **Step 1: Write unit tests (RED)** — cases: annotation `"true"` → skipped; `"false"`/`""`/`"1"`/absent → not skipped; `nil` live → not skipped.
- [ ] **Step 2: Implement `IsSkipped`** to pass.
- [ ] **Step 3: Run** `go test ./internal/deliver/... -run TestSkip` → PASS.
- [ ] **Step 4: Commit** `test(deliver): skip-classification helper + unit tests`.

- [ ] Task 2 complete

---

## Task 3: Render partition in the reconcile loop

**Files:**
- Modify: `internal/controller/dualdeploymentoperator_controller.go` (before `SortForApply` at the "6. Sort each render" step)

Introduce a `partitionRender(ctx, applier, manifests)` step that, for each manifest, calls `applier.Get`; on NotFound or any annotation ≠ `"true"` the manifest goes to `managed`, otherwise to `skipped`. It returns `(managed []manifest.Manifest, skippedIdentities []ddov1alpha1.ResourceStatus)` where each skipped identity carries `Kind/APIVersion/Namespace/Name`, `Health: Skipped`, a skip message, and the live object's existing `LastApplied` if recoverable from prior status. Only `managed` is sorted and passed to `applyAll`. Apply this to BOTH renders before their respective apply calls.

- [ ] **Step 1:** Add `partitionRender` and wire it in before `SortForApply` for seed and shoot. Thread `skippedSeed` / `skippedShoot` identity lists down to prune and status.
- [ ] **Step 2:** Build. (No behavior change yet unless something is annotated — existing tests stay green.)
- [ ] **Step 3:** Run full controller suite → PASS (no regressions).
- [ ] **Step 4:** Commit `feat(controller): partition each render into managed + skipped`.

- [ ] Task 3 complete

---

## Task 4: RED+GREEN — hotfix survives repeated reconcile (apply suppression)

**Files:**
- Modify: `internal/controller/dualdeploymentoperator_controller_test.go`

- [ ] **Step 1 (RED):** Test: reconcile once (resource applied + owned), then annotate the live object `skip-reconcile: "true"` and mutate a DDO-owned field (e.g. a ConfigMap `data` key). Reconcile 3×. Assert the mutated field is unchanged AND the applier's `Apply` was not called for that resource (use a recording applier that counts Apply by name).
- [ ] **Step 2:** Run → FAILS (today Apply reverts the mutation).
- [ ] **Step 3 (GREEN):** Confirm the Task 3 partition excludes the skipped manifest from `applyAll`. Make the test pass.
- [ ] **Step 4:** Run full suite → PASS. Commit (RED then GREEN as separate commits).

- [ ] Task 4 complete

---

## Task 5: RED+GREEN — skipped resource is never pruned

**Files:**
- Modify: `internal/controller/dualdeploymentoperator_controller_test.go`
- Modify: `internal/controller/dualdeploymentoperator_controller.go` (prune "current" set = `managed ∪ skipped`)

- [ ] **Step 1 (RED):** Test: a resource applied last cycle is now annotated skip (so it is absent from `managed` this cycle). Seed prior status with its identity. Reconcile. Assert the live object is NOT deleted and remains in `status.*Resources`.
- [ ] **Step 2:** Run → FAILS (prune deletes it as an orphan).
- [ ] **Step 3 (GREEN):** In `prune` (or its caller), union the skipped identities into the "current"/"present" key set so the skipped identity is never in `prev − current`.
- [ ] **Step 4:** Add the companion test: a genuine removal (not annotated) IS still pruned while a skipped resource in the same render is retained.
- [ ] **Step 5:** Run full suite → PASS. Commit.

- [ ] Task 5 complete

---

## Task 6: RED+GREEN — status shows Skipped + Ready reason ResourcesSkipped + ReconcileSkipped event

**Files:**
- Modify: `internal/controller/dualdeploymentoperator_controller.go` (status write + `computeConditions` + event emission)
- Modify: `internal/controller/dualdeploymentoperator_controller_test.go`

- [ ] **Step 1 (RED):** Test: with a skipped resource present, assert (a) its `status.*Resources` entry has `health: Skipped`; (b) the Ready condition is `False`/`ResourcesSkipped`; (c) a `Normal`/`ReconcileSkipped` Event is recorded on the CR naming the resource (use a `record.FakeRecorder`-style capture consistent with existing event tests). Second test: a `Degraded` + a `Skipped` resource → Ready reason is `ResourcesDegraded` (precedence).
- [ ] **Step 2:** Run → FAILS.
- [ ] **Step 3 (GREEN):** Append skipped identities to the render's status slice; extend `computeConditions` with precedence `Degraded → Skipped → Progressing → Healthy`; emit `r.Recorder.Eventf(cr, nil, corev1.EventTypeNormal, "ReconcileSkipped", "<action>", "...")` when any resource is skipped (guarded by `r.Recorder != nil`, mirroring `recordShootUnreachable`).
- [ ] **Step 4:** Run full suite → PASS. Commit.

- [ ] Task 6 complete

---

## Task 7: RED+GREEN — un-skip resumes SSA drift-correction

**Files:**
- Modify: `internal/controller/dualdeploymentoperator_controller_test.go`

- [ ] **Step 1 (RED):** Test: skip a resource + mutate a DDO-owned field (survives); then remove the annotation and reconcile. Assert the field is corrected back to the rendered value and no SSA conflict error occurs (ownership was retained).
- [ ] **Step 2:** Run → should PASS once Tasks 3–4 are in (un-skip is just re-inclusion in `managed`). If it fails, the partition is mis-classifying; fix.
- [ ] **Step 3:** Commit.

- [ ] Task 7 complete

---

## Task 8: RED+GREEN — CR deletion deletes skipped resources

**Files:**
- Modify: `internal/controller/dualdeploymentoperator_controller_test.go`
- Verify (likely no change): `reconcileDelete` iterates `status.*Resources`, which already includes skipped entries.

- [ ] **Step 1 (RED/characterization):** Test: with a skipped resource tracked in status, delete the CR. Assert the skipped resource is deleted from its target cluster (owned-by guard passes because ownership was retained).
- [ ] **Step 2:** Run → likely PASS already (teardown iterates status inventory, which now carries skipped entries). If it fails because skipped entries lack a field `reconcileDelete` needs, fix the status entry shape in Task 3.
- [ ] **Step 3:** Commit.

- [ ] Task 8 complete

---

## Task 9: Full verification — suite, lint, build, manifests, coverage

**Files:** none (verification only)

- [ ] **Step 1:** `KUBEBUILDER_ASSETS=$(setup-envtest use 1.36 -p path) go test ./...` → PASS all packages.
- [ ] **Step 2:** `make run-golangci-lint` → no new violations.
- [ ] **Step 3:** `go build ./...` → exit 0.
- [ ] **Step 4:** `make manifests` → confirm no uncommitted CRD diff (enum already regenerated in Task 1).
- [ ] **Step 5:** Coverage check — confirm the new code paths (partition, prune union, Skipped status/condition) are covered; the DoD requires no coverage decrease. Note any gaps + justification.

- [ ] Task 9 complete

---

## Task 10: Docs + alerts/troubleshooting + rollout

**Files:**
- Modify: `docs/design.md`, `README.md`
- Add (if the repo has an alerts/runbook location): troubleshooting note for a stuck skip.

- [ ] **Step 1:** `docs/design.md` — document the drift-exemption capability: annotation trigger, whole-resource granularity, ownership retention, partition/prune/status model, Ready `ResourcesSkipped`, `ReconcileSkipped` event, CR-delete semantics, no-TTL.
- [ ] **Step 2:** `README.md` — operator-facing usage: how to annotate for a hotfix, how to un-skip, that the CR shows `Ready=False/ResourcesSkipped` while skipped.
- [ ] **Step 3:** Troubleshooting/alerts — document that a long-lived `ResourcesSkipped` is the signal a hotfix was never un-skipped; recommend alerting on `Ready=False` duration. (No new metric in this change — explain the alert is condition-based.)
- [ ] **Step 4:** Rollout note — additive enum + logic; follow-up issue for optional TTL auto-expiry and/or CR-spec declarative skip.
- [ ] **Step 5:** Commit docs.

- [ ] Task 10 complete
