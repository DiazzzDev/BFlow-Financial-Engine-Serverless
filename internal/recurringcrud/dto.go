package recurringcrud

import (
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

type requestBody struct {
	Title         string       `json:"title"`
	Description   *string      `json:"description"`
	Amount        *json.Number `json:"amount"`
	WalletID      *string      `json:"walletId"`
	CategoryID    *string      `json:"categoryId"`
	Type          string       `json:"type"`
	Frequency     string       `json:"frequency"`
	IntervalValue *int         `json:"intervalValue"`
	StartDate     *string      `json:"startDate"`
	EndDate       *string      `json:"endDate"`
}

type input struct {
	Title        string
	Description  *string
	Amount       money.Decimal
	WalletID     *string
	CategoryID   *string
	Type         string
	Frequency    string
	Interval     int
	StartDate    time.Time
	HasStartDate bool
	Language     string
	EndDate      *time.Time
}

type response struct {
	ID                string        `json:"id"`
	Title             string        `json:"title"`
	Amount            money.Decimal `json:"amount"`
	Type              string        `json:"type"`
	Frequency         string        `json:"frequency"`
	IntervalValue     int           `json:"intervalValue"`
	StartDate         string        `json:"startDate"`
	EndDate           *string       `json:"endDate"`
	NextExecutionDate string        `json:"nextExecutionDate"`
	Active            bool          `json:"active"`
	WalletID          string        `json:"walletId"`
	CategoryID        *string       `json:"categoryId"`
}

type storedRecurring struct {
	response
	UserID string
}
