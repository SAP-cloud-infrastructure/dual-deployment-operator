# Verification Plan: reconcile-skip

> Status: **planned** — this change is authored but not yet implemented. This file records the verification contract to satisfy before archive. It is completed (with commit hashes + results) during/after implementation.

Base: `origin/main`. Capability: new `reconcile-skip`; modified `reconcile-loop`, `resource-delivery`, `crd-types`.

## Acceptance Criteria → evidence (fill in during implementation)

| # | Acceptance criterion (from ticket) | Verifying test / artifact | Status |
|---|---|---|---|
| 1 | Skipped resource is NOT re-applied — manual hotfix survives repeated reconciles | envtest: hotfix-survives (Task 4); asserts field unchanged + `Apply` not called | ☐ |
| 2 | Skipped resource is NOT pruned while skipped | envtest: not-pruned (Task 5) + companion genuine-removal-still-pruned | ☐ |
| 3 | Skipped resources tracked in `status.*Resources` + surfaced (status + event + Ready condition) | envtest: status `Skipped` + Ready `ResourcesSkipped` + `ReconcileSkipped` event; precedence vs `Degraded` (Task 6) | ☐ |
| 4 | Removing the marker resumes SSA drift-correction cleanly | envtest: un-skip resumes (Task 7); no SSA conflict | ☐ |
| 5 | CR-deletion behavior for skipped resources explicitly defined + tested | envtest: CR-delete deletes skipped (Task 8) | ☐ |
| 6 | Behavior documented in `docs/design.md` + `README.md` | docs diff (Task 10) | ☐ |

## Definition of Done → evidence

| DoD item | How satisfied | Status |
|---|---|---|
| Unit + integration tests | Unit: `IsSkipped` classifier (Task 2). Integration: envtest Tasks 4–8 | ☐ |
| Documentation up-to-date | `docs/design.md` + `README.md` (Task 10) | ☐ |
| Works in QA | Deploy to QA, annotate a live resource, confirm hotfix sticks + Ready=False/ResourcesSkipped; remove annotation, confirm drift-correction resumes | ☐ |
| No coverage decrease | `go test -coverprofile` before/after; new paths covered (Task 9 Step 5) | ☐ |
| Alerts + troubleshooting | Condition-based: alert on `Ready=False` duration (long-lived `ResourcesSkipped` = forgotten un-skip). No new metric — explained in docs (Task 10 Step 3) | ☐ |
| Rollout plan / follow-up | Additive enum + logic, ship in normal release; follow-up issue for optional TTL auto-expiry and/or declarative CR-spec skip | ☐ |

## Spec scenario coverage (to confirm each maps to a test)

**reconcile-skip (new):**
- Annotation `"true"` marks skipped / non-`"true"` means managed / NotFound is managed → unit (`IsSkipped`) + partition test
- Only managed manifests applied; skipped identities computed → partition test
- Manual hotfix survives repeated reconciles; `Apply` never called → Task 4
- Skipped not pruned; genuine removal still pruned → Task 5
- Skipped stays in status as `Skipped` → Task 6
- Ready `ResourcesSkipped`; `Degraded` outranks `Skipped` → Task 6
- `ReconcileSkipped` event emitted for a skipped resource → Task 6
- Un-skip resumes SSA, no conflict → Task 7
- CR deletion deletes skipped → Task 8

**reconcile-loop (modified):** partition before apply; prune `managed ∪ skipped`; status `Skipped` + Ready precedence → Tasks 3, 5, 6.

**resource-delivery (modified):** managed force-applied; skipped never reaches `Apply` → Task 4.

**crd-types (modified):** enum includes `Skipped`; `Skipped` validates against CRD → Task 1 (`make manifests`) + any status-write test.

## Verification commands

- Suite: `KUBEBUILDER_ASSETS=$(setup-envtest use 1.36 -p path) go test ./...`
- Lint: `make run-golangci-lint`
- Build: `go build ./...`
- Manifests clean: `make manifests && git diff --exit-code config/crd/`
- RED→GREEN proof: revert the production change, confirm Tasks 4–6 FAIL; restore, confirm PASS.

## Final assessment

_To be completed after implementation._ Expected: all acceptance criteria + DoD items checked, all spec scenarios mapped to passing tests, RED→GREEN proven, lint/build clean, no coverage decrease.
