package logging

import "testing"

func TestLogConfig_Validate(t *testing.T) {
	if err := (LogConfig{Level: "INFO", Output: "console", Format: "plain"}).Validate(); err != nil {
		t.Fatalf("unexpected error for a valid config: %v", err)
	}
	if err := (LogConfig{Format: "jsno"}).Validate(); err == nil {
		t.Fatal("expected an error for an invalid format")
	}
	if err := (LogConfig{Level: "VERBOSE"}).Validate(); err == nil {
		t.Fatal("expected an error for an invalid level")
	}
	if err := (LogConfig{MaxAge: -1}).Validate(); err == nil {
		t.Fatal("expected an error for a negative MaxAge")
	}
}
