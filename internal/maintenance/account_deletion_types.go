package maintenance

import (
	"context"
	"time"
)

// AccountDeletionCandidate identifies an account ready for definitive deletion.
type AccountDeletionCandidate struct {
	UserID string `json:"userId"`
}

// AccountDeletionPlan reports the rows, wallets, and objects affected by deletion.
type AccountDeletionPlan struct {
	UserID                   string   `json:"userId"`
	SharedWalletIDs          []string `json:"sharedWalletIds"`
	PersonalWalletIDs        []string `json:"personalWalletIds"`
	ReceiptObjectKeys        []string `json:"receiptObjectKeys"`
	Budgets                  int64    `json:"budgets"`
	RecurringTransactions    int64    `json:"recurringTransactions"`
	PersonalExpenses         int64    `json:"personalExpenses"`
	PersonalIncomes          int64    `json:"personalIncomes"`
	PersonalTransfers        int64    `json:"personalTransfers"`
	PersonalReceiptUploads   int64    `json:"personalReceiptUploads"`
	SharedContributions      int64    `json:"sharedContributions"`
	ReceiptUploadsReassigned int64    `json:"receiptUploadsReassigned"`
	ReceiptFilesReassigned   int64    `json:"receiptFilesReassigned"`
	Memberships              int64    `json:"memberships"`
	Subscriptions            int64    `json:"subscriptions"`
	Payments                 int64    `json:"payments"`
	CognitoIdentityPresent   bool     `json:"cognitoIdentityPresent"`
	ProfilePicturePreserved  bool     `json:"profilePicturePreserved"`
}

// AccountDeletionRepository stores plans and performs ordered account deletion.
type AccountDeletionRepository interface {
	DueAccountDeletions(context.Context, time.Time) ([]AccountDeletionCandidate, error)
	PlanAccountDeletion(context.Context, string) (AccountDeletionPlan, error)
	HardDeleteAccount(context.Context, string, time.Time, func(context.Context, string) error, func(context.Context, string) error) (bool, error)
}

// CognitoAccountDeleter removes a user's Cognito identity.
type CognitoAccountDeleter interface {
	DeleteUser(context.Context, string) error
}
