package recurring

import (
	"time"
)

// Scheduled is the public type used by this package.
type Scheduled struct {
	ID          string
	UserID      string
	UserStatus  string
	Language    string
	Type        string
	Title       string
	Description *string
	Amount      string
	WalletID    string
	CategoryID  *string
	Frequency   string
	Interval    int
	NextDate    time.Time
	EndDate     *time.Time
}

// ScheduleState is the public type used by this package.
type ScheduleState struct {
	NextDate time.Time
	Active   bool
}

// FailureNotification is the public type used by this package.
type FailureNotification struct {
	To, UserName, Title, Amount, Reason, Language string
	Attempts                                      int
	Deactivated                                   bool
}
