<!--
SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
SPDX-License-Identifier: Apache-2.0
-->

## MODIFIED Requirements

### Requirement: DualDeploymentOperatorStatus with health tracking types

`DualDeploymentOperatorStatus` MUST declare all fields that later phases will populate, so the CRD status subresource shape is stable from v1:

```go
type DualDeploymentOperatorStatus struct {
    SeedResources   []ResourceStatus   `json:"seedResources,omitempty"`
    ShootResources []ResourceStatus   `json:"shootResources,omitempty"`
    Conditions      []metav1.Condition `json:"conditions,omitempty"`
    LastReconcile   *metav1.Time       `json:"lastReconcile,omitempty"`
}

type ResourceStatus struct {
    Kind        string       `json:"kind"`
    APIVersion  string       `json:"apiVersion"`
    Namespace   string       `json:"namespace,omitempty"`
    Name        string       `json:"name"`
    Health      HealthState  `json:"health"`
    LastApplied *metav1.Time `json:"lastApplied,omitempty"`
    Message     string       `json:"message,omitempty"`
}

type HealthState string
const (
    HealthHealthy     HealthState = "Healthy"
    HealthProgressing HealthState = "Progressing"
    HealthDegraded    HealthState = "Degraded"
    HealthUnknown     HealthState = "Unknown"
    HealthSkipped     HealthState = "Skipped"
)
```

`HealthState` MUST have `+kubebuilder:validation:Enum=Healthy;Progressing;Degraded;Unknown;Skipped`. The `Skipped` value denotes a resource exempted from reconciliation by the skip-reconcile annotation: not applied this cycle, retained in `status.*Resources`, and never pruned. The enum MUST be regenerated into the CRD manifest via `make manifests` so the API server accepts `Skipped` in `status.seedResources[].health` and `status.shootResources[].health`.

#### Scenario: Status subresource is enabled

- **WHEN** the CRD is applied to a cluster
- **THEN** the CRD's `spec.versions[0].subresources.status` is set to `{}`
- **AND** `kubectl edit ddo <name>` does not permit spec changes when only status is edited

#### Scenario: Empty status round-trips

- **WHEN** the no-op reconciler processes a CR
- **THEN** `status.seedResources`, `status.shootResources`, `status.conditions`, and `status.lastReconcile` remain unset

#### Scenario: HealthState enum includes Skipped

- **WHEN** a maintainer runs `make manifests`
- **THEN** the generated CRD constrains `status.seedResources[].health` and `status.shootResources[].health` to the set `{Healthy, Progressing, Degraded, Unknown, Skipped}`

#### Scenario: Skipped health validates against the CRD

- **WHEN** the reconciler writes a `ResourceStatus` with `health: Skipped`
- **THEN** the API server accepts the status update without an enum-validation error
