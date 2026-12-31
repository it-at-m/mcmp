package main

import (
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

func TestMapEnvironmentToCmdb(t *testing.T) {
	tests := []struct {
		name        string
		environment db.EnvironmentType
		want        snow.CMDBEnvironment
		wantErr     bool
	}{
		{name: "production", environment: db.EnvironmentTypeP, want: snow.CMDBEnvironmentProduction},
		{name: "test", environment: db.EnvironmentTypeK, want: snow.CMDBEnvironmentTest},
		{name: "development is not supported", environment: db.EnvironmentTypeD, wantErr: true},
		{name: "empty is not supported", environment: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mapEnvironmentToCmdb(tt.environment)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for environment %q, got nil", tt.environment)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
