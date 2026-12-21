package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBulkLaunchCapacity(t *testing.T) {
	tests := []struct {
		name                    string
		capacity                int
		consumedCapacity        int
		capacityGreedinessPct   int
		syntheticPerJobCapacity int
		want                    int
	}{
		{name: "volle Kapazitaet", capacity: 100, consumedCapacity: 0, capacityGreedinessPct: 80, syntheticPerJobCapacity: 10, want: 8},
		{name: "teilweise verbraucht", capacity: 200, consumedCapacity: 20, capacityGreedinessPct: 80, syntheticPerJobCapacity: 10, want: 14},
		{name: "Greediness 100 Prozent", capacity: 100, consumedCapacity: 0, capacityGreedinessPct: 100, syntheticPerJobCapacity: 1, want: 100},
		{name: "Restkapazitaet kleiner als ein Job", capacity: 100, consumedCapacity: 95, capacityGreedinessPct: 80, syntheticPerJobCapacity: 10, want: 0},
		{name: "Kapazitaet vollstaendig verbraucht", capacity: 50, consumedCapacity: 50, capacityGreedinessPct: 80, syntheticPerJobCapacity: 10, want: 0},
		{name: "mehr verbraucht als vorhanden", capacity: 40, consumedCapacity: 50, capacityGreedinessPct: 80, syntheticPerJobCapacity: 10, want: 0},
		{name: "keine Kapazitaet gemeldet", capacity: 0, consumedCapacity: 0, capacityGreedinessPct: 80, syntheticPerJobCapacity: 10, want: 0},
		{name: "ungueltige Greediness", capacity: 100, consumedCapacity: 0, capacityGreedinessPct: 0, syntheticPerJobCapacity: 10, want: 0},
		{name: "ungueltige synthetische Kapazitaet", capacity: 100, consumedCapacity: 0, capacityGreedinessPct: 80, syntheticPerJobCapacity: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := bulkLaunchCapacity(tt.capacity, tt.consumedCapacity, tt.capacityGreedinessPct, tt.syntheticPerJobCapacity)
			assert.Equal(t, tt.want, got)
		})
	}
}
