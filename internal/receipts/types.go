package receipts

import (
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

type Status string

const (
	StatusReceived   Status = "RECEIVED"
	StatusProcessing Status = "PROCESSING"
	StatusExtracted  Status = "EXTRACTED"
	StatusConfirmed  Status = "CONFIRMED"
	StatusFailed     Status = "FAILED"
	StatusDiscarded  Status = "DISCARDED"
)

type Receipt struct {
	ID                     string
	UserID                 string
	FileID                 string
	ObjectKey              string
	WalletID               string
	Status                 Status
	TextractJobID          string
	SuggestedType          *string
	SuggestedTitle         *string
	SuggestedAmount        *string
	SuggestedCategoryID    *string
	SuggestedDate          *string
	ConfidenceScore        *float64
	FailureReason          *string
	ResultingTransactionID *string
	CreatedAt              time.Time
}

type ExpenseField struct {
	Type       string   `json:"type"`
	Value      *string  `json:"value"`
	Confidence *float64 `json:"confidence"`
}

type Extraction struct {
	Type           string
	Title          *string
	Amount         *string
	Date           *string
	Confidence     *float64
	RawPayloadJSON string
}

type RegisterInput struct {
	FileID   string `json:"fileId"`
	WalletID string `json:"walletId"`
}

// DirectUploadInput is the multipart file and optional wallet from a receipt request.
type DirectUploadInput struct {
	Filename    string
	ContentType string
	Content     []byte
	WalletID    string
}

type ConfirmInput struct {
	Type        string      `json:"type"`
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	Amount      json.Number `json:"amount"`
	CategoryID  *string     `json:"categoryId"`
	Date        *string     `json:"date"`
}

type Response struct {
	ID                  string       `json:"id"`
	FileID              string       `json:"fileId"`
	WalletID            string       `json:"walletId"`
	Status              Status       `json:"status"`
	SuggestedType       *string      `json:"suggestedType"`
	SuggestedTitle      *string      `json:"suggestedTitle"`
	SuggestedAmount     *json.Number `json:"suggestedAmount"`
	SuggestedCategoryID *string      `json:"suggestedCategoryId"`
	SuggestedDate       *string      `json:"suggestedDate"`
	ConfidenceScore     *float64     `json:"confidenceScore"`
	FailureReason       *string      `json:"failureReason"`
	ResultingExpenseID  *string      `json:"resultingExpenseId"`
	CreatedAt           time.Time    `json:"createdAt"`
}

type Confirmation struct {
	Type string
	ID   string
}

func response(receipt Receipt) Response {
	var amount *json.Number
	if receipt.SuggestedAmount != nil {
		value := json.Number(*receipt.SuggestedAmount)
		amount = &value
	}
	return Response{
		ID: receipt.ID, FileID: receipt.FileID, WalletID: receipt.WalletID, Status: receipt.Status,
		SuggestedType: receipt.SuggestedType, SuggestedTitle: receipt.SuggestedTitle,
		SuggestedAmount: amount, SuggestedCategoryID: receipt.SuggestedCategoryID,
		SuggestedDate: receipt.SuggestedDate, ConfidenceScore: receipt.ConfidenceScore,
		FailureReason: receipt.FailureReason, ResultingExpenseID: receipt.ResultingTransactionID,
		CreatedAt: receipt.CreatedAt,
	}
}

type snsEnvelope struct {
	Type    string `json:"Type"`
	Message string `json:"Message"`
}

type textractNotification struct {
	JobID  string `json:"JobId"`
	Status string `json:"Status"`
	API    string `json:"API"`
}
