package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	config, err := configFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	client := &http.Client{Timeout: config.timeout}
	result, err := compareMap(context.Background(), config, client)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Printf("Read-only comparison: %d checked, %d matched, %d mismatched, %d skipped (no route fixture).\n", result.checked, result.matched, result.mismatched, result.skipped)
	if result.mismatched > 0 {
		os.Exit(1)
	}
}

func configFromEnv() (config, error) {
	result := config{
		v1BaseURL:    os.Getenv("COMPARE_V1_BASE_URL"),
		v2BaseURL:    os.Getenv("COMPARE_V2_BASE_URL"),
		accessToken:  os.Getenv("COMPARE_ACCESS_TOKEN"),
		fixturesPath: os.Getenv("COMPARE_ROUTE_FIXTURES_JSON"),
		mapPath:      "docs/v2-endpoint-map.json",
		timeout:      20 * time.Second,
	}
	if result.v1BaseURL == "" || result.v2BaseURL == "" || result.accessToken == "" {
		return config{}, fmt.Errorf("set COMPARE_V1_BASE_URL, COMPARE_V2_BASE_URL, and COMPARE_ACCESS_TOKEN")
	}
	if err := validateBaseURL(result.v1BaseURL); err != nil {
		return config{}, fmt.Errorf("COMPARE_V1_BASE_URL must be an absolute HTTP(S) URL")
	}
	if err := validateBaseURL(result.v2BaseURL); err != nil {
		return config{}, fmt.Errorf("COMPARE_V2_BASE_URL must be an absolute HTTP(S) URL")
	}
	return result, nil
}
