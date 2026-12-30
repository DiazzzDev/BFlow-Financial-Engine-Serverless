package main

import "testing"

func TestAccountHardDeletionEmergencySwitchDefaultsDisabled(t *testing.T) {
	t.Setenv("ACCOUNT_HARD_DELETION_ENABLED", "")
	enabled, err := accountHardDeletionEnabledFromEnv()
	if err != nil || enabled {
		t.Fatalf("default enabled=%t err=%v; want disabled", enabled, err)
	}
	t.Setenv("ACCOUNT_HARD_DELETION_ENABLED", "true")
	enabled, err = accountHardDeletionEnabledFromEnv()
	if err != nil || !enabled {
		t.Fatalf("configured enabled=%t err=%v; want enabled", enabled, err)
	}
	t.Setenv("ACCOUNT_HARD_DELETION_ENABLED", "not-a-bool")
	if _, err := accountHardDeletionEnabledFromEnv(); err == nil {
		t.Fatal("invalid emergency switch value must fail configuration")
	}
}
