package utils

import (
	"reflect"
	"testing"
)

func TestStringCollectorAdd(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   []string
	}{
		{
			name:   "empty collector",
			values: nil,
			want:   []string{},
		},
		{
			name:   "trims empty values and duplicates",
			values: []string{" a ", "a", "", "   ", "b"},
			want:   []string{"a", "b"},
		},
		{
			name:   "keeps insertion order",
			values: []string{"c", "a", "b"},
			want:   []string{"c", "a", "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := NewStringCollector()
			for _, value := range tt.values {
				collector.Add(value)
			}
			if got := collector.Values(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Values() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStringCollectorZeroValue(t *testing.T) {
	var collector StringCollector
	collector.Add("x")
	collector.Add("x")

	if got := collector.Values(); !reflect.DeepEqual(got, []string{"x"}) {
		t.Fatalf("Values() = %v, want [x]", got)
	}
}

func TestStringCollectorAddPtr(t *testing.T) {
	collector := NewStringCollector()
	collector.AddPtr(nil)

	value := " x "
	collector.AddPtr(&value)

	empty := "   "
	collector.AddPtr(&empty)

	if got := collector.Values(); !reflect.DeepEqual(got, []string{"x"}) {
		t.Fatalf("Values() = %v, want [x]", got)
	}
}

func TestStringCollectorValuesReturnsCopy(t *testing.T) {
	collector := NewStringCollector()
	collector.Add("a")

	values := collector.Values()
	values[0] = "changed"

	if got := collector.Values(); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("Values() = %v, want [a]", got)
	}
}
