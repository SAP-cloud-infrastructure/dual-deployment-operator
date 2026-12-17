// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package manifest

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// IsSkipped reports whether a live cluster object is marked skip-reconcile:
// drift-exempt. It returns true only when live is non-nil and carries the
// SkipReconcileAnnotation set to SkipReconcileValue ("true"). A nil live object
// (the resource does not exist yet, e.g. GET returned NotFound) is NOT skipped —
// it must be created/applied normally; you cannot annotate an object that does
// not exist. Any annotation value other than "true" is likewise not skipped.
func IsSkipped(live *unstructured.Unstructured) bool {
	if live == nil {
		return false
	}
	return live.GetAnnotations()[SkipReconcileAnnotation] == SkipReconcileValue
}
