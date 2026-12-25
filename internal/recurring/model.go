package recurring

import (
	"time"
)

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

type ScheduleState struct {
	NextDate time.Time
	Active   bool
}

type FailureNotification struct {
	To, UserName, Title, Amount, Reason, Language string
	Attempts                                      int
	Deactivated                                   bool
}
