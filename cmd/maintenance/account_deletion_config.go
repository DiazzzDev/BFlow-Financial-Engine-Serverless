package main

import (
	"fmt"
	"os"
	"strconv"
)

func accountHardDeletionEnabledFromEnv() (bool, error) {
	value := os.Getenv("ACCOUNT_HARD_DELETION_ENABLED")
	if value == "" {
		return false, nil
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("ACCOUNT_HARD_DELETION_ENABLED must be true or false: %w", err)
	}
	return enabled, nil
}
