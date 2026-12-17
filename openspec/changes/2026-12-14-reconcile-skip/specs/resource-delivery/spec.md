<!--
SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
SPDX-License-Identifier: Apache-2.0
-->

## MODIFIED Requirements

### Requirement: Server-side apply with forced ownership

`SSAApplier.Apply` SHALL write the manifest using Kubernetes Server-Side Apply (`client.Apply`) with a fixed field manager `dual-deployment-operator` and `client.ForceOwnership`, so the operator authoritatively owns every field it submits and reclaims fields from stale managers without a read-modify-write loop. A resource classified as skip-exempt (its live object carries `dual-deployment-operator.cc.sap/skip-reconcile: "true"`) SHALL NOT reach `SSAApplier.Apply`: the reconcile loop's render-partition step (see the reconcile-skip capability) excludes it from the managed set before apply, so `ForceOwnership` never runs on it and a manual hotfix to a DDO-owned field survives. The applier itself is unchanged for managed resources — it still forces ownership unconditionally on everything it is handed.

#### Scenario: Apply uses SSA with the operator field manager

- **WHEN** `Apply` writes a resource to the target cluster
- **THEN** the request is a Server-Side Apply patch with field owner `dual-deployment-operator`
- **AND** `ForceOwnership` is set so conflicts on operator-owned fields are resolved in the operator's favor

#### Scenario: Internal annotations are stripped before apply

- **WHEN** a manifest carrying the internal origin annotation (`dual-deployment-operator.cc.sap/origin`) is applied
- **THEN** that annotation is removed from the submitted object before the apply
- **AND** it is never persisted on the live target object

#### Scenario: Skip-exempt resource never reaches Apply

- **WHEN** a resource's live object is annotated `skip-reconcile: "true"` and the reconcile loop partitions it into the skipped set
- **THEN** `SSAApplier.Apply` is not called for that resource
- **AND** no `ForceOwnership` patch is issued against it, so a manual edit to a DDO-owned field is not reverted
