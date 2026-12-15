// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package manifest

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestIsSkipped(t *testing.T) {
	withAnnotations := func(anns map[string]string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{}
		if anns != nil {
			u.SetAnnotations(anns)
		}
		return u
	}

	cases := []struct {
		name string
		live *unstructured.Unstructured
		want bool
	}{
		{"annotation true => skipped", withAnnotations(map[string]string{SkipReconcileAnnotation: "true"}), true},
		{"annotation false => not skipped", withAnnotations(map[string]string{SkipReconcileAnnotation: "false"}), false},
		{"annotation empty => not skipped", withAnnotations(map[string]string{SkipReconcileAnnotation: ""}), false},
		{"annotation 1 => not skipped", withAnnotations(map[string]string{SkipReconcileAnnotation: "1"}), false},
		{"annotation True (wrong case) => not skipped", withAnnotations(map[string]string{SkipReconcileAnnotation: "True"}), false},
		{"annotation absent => not skipped", withAnnotations(map[string]string{"other": "x"}), false},
		{"no annotations map => not skipped", withAnnotations(nil), false},
		{"nil live (NotFound) => not skipped", nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsSkipped(tc.live); got != tc.want {
				t.Errorf("IsSkipped() = %v, want %v", got, tc.want)
			}
		})
	}
}
