package main

import (
	"fmt"
	"os"
	"strconv"
)

func avatarMaxFileSize() (int64, error) {
	value := os.Getenv("AVATAR_MAX_FILE_SIZE_BYTES")
	if value == "" {
		return 2 * 1024 * 1024, nil
	}
	limit, err := strconv.ParseInt(value, 10, 64)
	if err != nil || limit <= 0 {
		return 0, fmt.Errorf("AVATAR_MAX_FILE_SIZE_BYTES must be a positive integer")
	}
	return limit, nil
}
