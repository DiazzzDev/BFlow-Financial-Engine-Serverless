package notifications

import "github.com/diazzzdev/bflow-serverless/internal/platform/timex"

// Notification is the public type used by this package.
type Notification struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Message     string             `json:"message"`
	Type        string             `json:"type"`
	Read        *bool              `json:"read"`
	CreatedAt   *timex.InstantTime `json:"createdAt"`
	ReferenceID *string            `json:"referenceId"`
}
