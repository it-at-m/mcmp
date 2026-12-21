package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAppendUniqueInts(t *testing.T) {
	tests := []struct {
		name      string
		values    []int
		newValues []int
		want      []int
	}{
		{
			name:      "leere Basis und leere neue Werte",
			values:    []int{},
			newValues: nil,
			want:      []int{},
		},
		{
			name:      "leere Basis wird befuellt",
			values:    []int{},
			newValues: []int{24, 88},
			want:      []int{24, 88},
		},
		{
			name:      "keine Ueberschneidung haengt an",
			values:    []int{1, 2},
			newValues: []int{3, 4},
			want:      []int{1, 2, 3, 4},
		},
		{
			name:      "bereits vorhandene Werte werden uebersprungen",
			values:    []int{24, 88},
			newValues: []int{88, 91},
			want:      []int{24, 88, 91},
		},
		{
			name:      "Duplikate innerhalb der neuen Werte werden uebersprungen",
			values:    []int{24},
			newValues: []int{88, 88, 24},
			want:      []int{24, 88},
		},
		{
			name:      "Reihenfolge des ersten Auftretens bleibt erhalten",
			values:    []int{88, 24},
			newValues: []int{88, 42, 24},
			want:      []int{88, 24, 42},
		},
		{
			name:      "MCMP-Label nach benutzerdefinierten Labels",
			values:    []int{24, 88},
			newValues: []int{4711},
			want:      []int{24, 88, 4711},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appendUniqueInts(tt.values, tt.newValues...)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAppendUniqueIntsPreservesIndependentSlices(t *testing.T) {
	base := make([]int, 0, 4)
	base = appendUniqueInts(base, 1, 2)
	got := appendUniqueInts(base, 3)

	assert.Equal(t, []int{1, 2}, base)
	assert.Equal(t, []int{1, 2, 3}, got)
}
