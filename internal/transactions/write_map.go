package transactions

import (
	"context"
	"fmt"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type storedTransaction struct {
	ID          string
	WalletID    string
	Amount      string
	CategoryID  pgtype.Text
	Recurring   pgtype.Bool
	Pattern     pgtype.Text
	RecurringID pgtype.Text
}

func loadWriteResponse(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id, kind string) (WriteResponse, error) {
	var item WriteResponse
	var description, categoryID, categoryName, categoryType, categoryIcon, categoryColor pgtype.Text
	var recurring pgtype.Bool
	var confidence pgtype.Float8
	var pattern, recurringID, receiptID pgtype.Text
	if err := queryer.QueryRow(ctx, loadWriteResponseSQL(tableFor(kind)), id).Scan(
		&item.ID, &item.Title, &description, &item.Amount, &item.Date,
		&categoryID, &categoryName, &categoryType, &categoryIcon, &categoryColor,
		&recurring, &item.WalletID, &item.WalletName, &item.ContributorID,
		&item.ContributorName, &item.Source, &item.CreatedAt, &item.EditCount,
		&item.CategorizationChanges, &confidence, &pattern, &recurringID, &receiptID,
	); err != nil {
		return WriteResponse{}, fmt.Errorf("map %s response row: %w", kind, err)
	}
	item.Kind = kind
	item.Description = textPointer(description)
	if categoryID.Valid {
		item.Category = &CategoryWriteResponse{ID: categoryID.String, Name: categoryName.String, Type: categoryType.String,
			Icon: textPointer(categoryIcon), Color: textPointer(categoryColor)}
	}
	if recurring.Valid {
		item.Recurring = &recurring.Bool
	}
	if confidence.Valid {
		item.ConfidenceScore = &confidence.Float64
	}
	item.RecurrencePattern = textPointer(pattern)
	item.RecurringTransactionID = textPointer(recurringID)
	item.ReceiptFileID = textPointer(receiptID)
	return item, nil
}

// MarshalJSON performs the corresponding operation for this package.
func (item WriteResponse) MarshalJSON() ([]byte, error) { return marshalWriteResponse(item) }

func marshalWriteResponse(item WriteResponse) ([]byte, error) {
	if item.Kind == "income" {
		createdAt := any(item.CreatedAt)
		if item.Quick {
			createdAt = nil
		}
		return json.Marshal(struct {
			ID                     string                 `json:"id"`
			Title                  string                 `json:"title"`
			Description            *string                `json:"description"`
			Amount                 any                    `json:"amount"`
			Date                   string                 `json:"date"`
			Category               *CategoryWriteResponse `json:"category"`
			WalletID               string                 `json:"walletId"`
			WalletName             string                 `json:"walletName"`
			ContributorID          string                 `json:"contributorId"`
			ContributorName        string                 `json:"contributorName"`
			Source                 string                 `json:"source"`
			CreatedAt              any                    `json:"createdAt"`
			EditCount              int                    `json:"editCount"`
			CategorizationChanges  int                    `json:"categorizationChanges"`
			ConfidenceScore        *float64               `json:"confidenceScore"`
			Recurring              *bool                  `json:"recurring"`
			RecurrencePattern      *string                `json:"recurrencePattern"`
			RecurringTransactionID *string                `json:"recurringTransactionId"`
		}{item.ID, item.Title, item.Description, item.Amount, item.Date, item.Category, item.WalletID, item.WalletName,
			item.ContributorID, item.ContributorName, item.Source, createdAt, item.EditCount, item.CategorizationChanges,
			item.ConfidenceScore, item.Recurring, item.RecurrencePattern, item.RecurringTransactionID})
	}
	editCount := any(item.EditCount)
	categorizationChanges := any(item.CategorizationChanges)
	if item.Quick {
		editCount = nil
		categorizationChanges = nil
	}
	return json.Marshal(struct {
		ID                     string                 `json:"id"`
		Title                  string                 `json:"title"`
		Description            *string                `json:"description"`
		Amount                 any                    `json:"amount"`
		Date                   string                 `json:"date"`
		Category               *CategoryWriteResponse `json:"category"`
		Recurring              *bool                  `json:"recurring"`
		WalletID               string                 `json:"walletId"`
		WalletName             string                 `json:"walletName"`
		ContributorID          string                 `json:"contributorId"`
		ContributorName        string                 `json:"contributorName"`
		Source                 string                 `json:"source"`
		CreatedAt              time.Time              `json:"createdAt"`
		EditCount              any                    `json:"editCount"`
		CategorizationChanges  any                    `json:"categorizationChanges"`
		ConfidenceScore        *float64               `json:"confidenceScore"`
		RecurrencePattern      *string                `json:"recurrencePattern"`
		RecurringTransactionID *string                `json:"recurringTransactionId"`
		ReceiptFileID          *string                `json:"receiptFileId"`
	}{item.ID, item.Title, item.Description, item.Amount, item.Date, item.Category, item.Recurring, item.WalletID, item.WalletName,
		item.ContributorID, item.ContributorName, item.Source, item.CreatedAt, editCount, categorizationChanges,
		item.ConfidenceScore, item.RecurrencePattern, item.RecurringTransactionID, item.ReceiptFileID})
}
