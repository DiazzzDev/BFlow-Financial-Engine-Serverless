package plans

import "errors"

// ErrNotFound indicates the requested plan is missing or inactive.
var ErrNotFound = errors.New("active plan not found")
