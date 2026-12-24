package transactions

import (
	"context"
	"encoding/json"
	"fmt"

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

func (item WriteResponse) MarshalJSON() ([]byte, error) { return marshalWriteResponse(item) }

func marshalWriteResponse(item WriteResponse) ([]byte, error) {
	type alias WriteResponse
	payload, err := json.Marshal(alias(item))
	if err != nil || item.Kind != "expense" {
		return payload, err
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(payload, &value); err != nil {
		return nil, err
	}
	receipt, err := json.Marshal(item.ReceiptFileID)
	if err != nil {
		return nil, err
	}
	value["receiptFileId"] = receipt
	return json.Marshal(value)
}
