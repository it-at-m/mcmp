package main

import "testing"

func TestQuickDiscoveryNeedsIncident_Threshold(t *testing.T) {
	tests := []struct {
		name         string
		attempts     int
		wantIncident bool
	}{
		{
			name:         "9 Versuche starten eine neue Quick Discovery",
			attempts:     9,
			wantIncident: false,
		},
		{
			name:         "10 Versuche erzeugen einen Incident",
			attempts:     10,
			wantIncident: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quickDiscoveryNeedsIncident(tt.attempts); got != tt.wantIncident {
				t.Fatalf("quickDiscoveryNeedsIncident(%d) = %v, want %v",
					tt.attempts, got, tt.wantIncident)
			}
		})
	}
}
