package recurringcrud

import "errors"

var (
	// ErrNotFound indicates the requested recurring transaction does not exist.
	ErrNotFound = errors.New("recurring transaction not found")
	// ErrAccessDenied indicates the transaction belongs to another user.
	ErrAccessDenied = errors.New("recurring transaction access denied")
	// ErrWalletDenied indicates the user is not a member of the requested wallet.
	ErrWalletDenied = errors.New("wallet access denied")
	// ErrNoWallet indicates the user has no wallet they own.
	ErrNoWallet = errors.New("no owned wallet found")
	// ErrCategoryAbsent indicates the requested category does not exist.
	ErrCategoryAbsent = errors.New("category not found")
	// ErrUserAbsent indicates the Cognito subject is not mapped to an application user.
	ErrUserAbsent = errors.New("user not found")
	// ErrUserInactive indicates the application user is not active.
	ErrUserInactive = errors.New("user account is not active")
	// ErrNoSubscription indicates the user has no active or past-due subscription.
	ErrNoSubscription = errors.New("user has no active subscription")
	// ErrPlanFeature indicates the plan has no recurring transactions feature entry.
	ErrPlanFeature = errors.New("recurring transactions feature is not configured")
	// ErrEndDateBeforeStart indicates the requested end date precedes the start date.
	ErrEndDateBeforeStart = errors.New("end date cannot be before the start date")
)

type planLimitViolation struct {
	featureName string
	enabled     bool
	limit       *int
}

func (err planLimitViolation) Error() string { return "recurring plan limit exceeded" }

type categoryTypeError struct {
	message string
}

func (err categoryTypeError) Error() string { return err.message }
