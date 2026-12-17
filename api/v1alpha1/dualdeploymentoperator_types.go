// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// Copyright 2026.
//
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// DualDeploymentOperatorSpec defines the desired state of DualDeploymentOperator.
type DualDeploymentOperatorSpec struct {
	Source      Source         `json:"source"`
	ShootAccess ShootAccessRef `json:"shootAccess"`
	// ShootNamespace is the target namespace for the shoot render and
	// delivery. Namespaced resources in the shoot render that omit an explicit
	// metadata.namespace are placed here; cluster-scoped resources are unaffected.
	// The seed render/delivery uses the CR's own metadata.namespace.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	ShootNamespace string `json:"shootNamespace"`
	// +optional
	Transformations []Transformation `json:"transformations,omitempty"`
	// +optional
	// +kubebuilder:default={crds:Retain}
	RetentionPolicy RetentionPolicy `json:"retentionPolicy,omitempty"`
	// +optional
	// +kubebuilder:validation:Enum=SeedFirst;ShootFirst
	// +kubebuilder:default=ShootFirst
	ApplyOrder string `json:"applyOrder,omitempty"`
}

// Source is a discriminated union — exactly one of Helm or Kustomize.
// +kubebuilder:validation:XValidation:rule="has(self.helm) != has(self.kustomize)",message="exactly one of source.helm or source.kustomize must be set"
type Source struct {
	// +optional
	Helm *HelmSource `json:"helm,omitempty"`
	// +optional
	Kustomize *KustomizeSource `json:"kustomize,omitempty"`
}

// HelmSource references a chart in an OCI registry. repo MUST be an oci:// reference.
// +kubebuilder:validation:XValidation:rule="self.repo.startsWith('oci://')",message="helm repo must be an oci:// reference"
type HelmSource struct {
	// +kubebuilder:validation:MinLength=1
	Repo string `json:"repo"`
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
	// +kubebuilder:validation:MinLength=1
	Version string `json:"version"`
	// +optional
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	Values *apiextensionsv1.JSON `json:"values,omitempty"`
	// +optional
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	SeedValues *apiextensionsv1.JSON `json:"seedValues,omitempty"`
	// +optional
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	ShootValues *apiextensionsv1.JSON `json:"shootValues,omitempty"`
	// AuthSecretRef optionally names a Secret (in the CR's namespace) holding
	// chart-pull credentials. When unset, the chart is pulled anonymously.
	// +optional
	AuthSecretRef *SecretReference `json:"authSecretRef,omitempty"`
}

// KustomizeSource references a kustomize root plus its two overlay subpaths.
// +kubebuilder:validation:XValidation:rule="self.url.matches('.*[?&]ref=.+')",message="kustomize url must include a pinned ref= query parameter"
type KustomizeSource struct {
	// +kubebuilder:validation:MinLength=1
	URL string `json:"url"`
	// +kubebuilder:validation:MinLength=1
	SeedPath string `json:"seedPath"`
	// +kubebuilder:validation:MinLength=1
	ShootPath string `json:"shootPath"`
	// AuthSecretRef optionally names a Secret (in the CR's namespace) holding
	// git HTTPS credentials. When unset, the root is fetched anonymously.
	// +optional
	AuthSecretRef *SecretReference `json:"authSecretRef,omitempty"`
}

// SecretReference names a Secret in the CR's own namespace holding source-pull
// credentials (keys: username/password/token). No namespace field — the Secret is
// always resolved in the CR's namespace, matching the shootAccess convention.
type SecretReference struct {
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

type ShootAccessRef struct {
	// +kubebuilder:validation:MinLength=1
	SecretName string `json:"secretName"`
	// +kubebuilder:validation:MinLength=1
	Server string `json:"server"`
	// +optional
	TokenKey string `json:"tokenKey,omitempty"`
	// +optional
	CAKey string `json:"caKey,omitempty"`
}

// Transformation is a discriminated union — exactly one field set per entry.
// +kubebuilder:validation:XValidation:rule="(has(self.patch) ? 1 : 0) + (has(self.rewriteWebhookURL) ? 1 : 0) + (has(self.filterKinds) ? 1 : 0) == 1",message="exactly one transformation type must be set per entry"
type Transformation struct {
	// +optional
	Patch *PatchSpec `json:"patch,omitempty"`
	// +optional
	RewriteWebhookURL *RewriteWebhookURLSpec `json:"rewriteWebhookURL,omitempty"`
	// +optional
	FilterKinds *FilterKindsSpec `json:"filterKinds,omitempty"`
}

// PatchSpec is a Kubernetes-native patch (strategic-merge XOR JSON Patch) with a target selector.
// +kubebuilder:validation:XValidation:rule="has(self.strategicMerge) != has(self.jsonPatch)",message="exactly one of patch.strategicMerge or patch.jsonPatch must be set"
type PatchSpec struct {
	Target Selector `json:"target"`
	// +optional
	// +kubebuilder:validation:Type=object
	// +kubebuilder:pruning:PreserveUnknownFields
	StrategicMerge *apiextensionsv1.JSON `json:"strategicMerge,omitempty"`
	// +optional
	JSONPatch []JSONPatchOp `json:"jsonPatch,omitempty"`
}

// JSONPatchOp is one RFC 6902 operation.
type JSONPatchOp struct {
	// +kubebuilder:validation:Enum=add;remove;replace;move;copy;test
	Op string `json:"op"`
	// +kubebuilder:validation:MinLength=1
	Path string `json:"path"`
	// +optional
	From string `json:"from,omitempty"`
	// +optional
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:pruning:PreserveUnknownFields
	Value *apiextensionsv1.JSON `json:"value,omitempty"`
}

type RewriteWebhookURLSpec struct {
	// +kubebuilder:validation:MinLength=1
	URLPrefix string `json:"urlPrefix"`
}

type FilterKindsSpec struct {
	// +kubebuilder:validation:MinItems=1
	Kinds []string `json:"kinds"`
	// +optional
	Source string `json:"source,omitempty"`
}

type Selector struct {
	// +optional
	Kind string `json:"kind,omitempty"`
	// +optional
	Name string `json:"name,omitempty"`
	// +optional
	Origin string `json:"origin,omitempty"`
}

type RetentionPolicy struct {
	// +optional
	// +kubebuilder:validation:Enum=Retain;Delete
	// +kubebuilder:default=Retain
	CRDs string `json:"crds,omitempty"`
}

// DualDeploymentOperatorStatus defines the observed state of DualDeploymentOperator.
type DualDeploymentOperatorStatus struct {
	// +optional
	SeedResources []ResourceStatus `json:"seedResources,omitempty"`
	// +optional
	ShootResources []ResourceStatus `json:"shootResources,omitempty"`
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
	// +optional
	LastReconcile *metav1.Time `json:"lastReconcile,omitempty"`
}

type ResourceStatus struct {
	Kind       string `json:"kind"`
	APIVersion string `json:"apiVersion"`
	// +optional
	Namespace string      `json:"namespace,omitempty"`
	Name      string      `json:"name"`
	Health    HealthState `json:"health"`
	// +optional
	LastApplied *metav1.Time `json:"lastApplied,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
}

// +kubebuilder:validation:Enum=Healthy;Progressing;Degraded;Unknown;Skipped
type HealthState string

const (
	HealthHealthy     HealthState = "Healthy"
	HealthProgressing HealthState = "Progressing"
	HealthDegraded    HealthState = "Degraded"
	HealthUnknown     HealthState = "Unknown"
	// HealthSkipped marks a resource exempted from reconciliation by the
	// skip-reconcile annotation: not applied this cycle, retained in the
	// status inventory, and never pruned.
	HealthSkipped HealthState = "Skipped"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=ddo
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].reason`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type DualDeploymentOperator struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   DualDeploymentOperatorSpec   `json:"spec,omitempty"`
	Status DualDeploymentOperatorStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type DualDeploymentOperatorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DualDeploymentOperator `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &DualDeploymentOperator{}, &DualDeploymentOperatorList{})
		return nil
	})
}
