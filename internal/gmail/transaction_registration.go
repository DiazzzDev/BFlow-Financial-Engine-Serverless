package gmail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type transactionRegistration struct {
	input           FinancialTransactionInput
	kind            string
	transactionType string
}

type registrationNotificationInput struct {
	userID          string
	transactionID   string
	transactionType string
	language        string
}

func (worker *ImportWorker) createTransaction(ctx context.Context, message ImportMessage, user User, parsed ParsedEmailTransaction) error {
	registration := prepareTransactionRegistration(worker.now(), message, user, parsed)
	tx, err := worker.database.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin Gmail transaction write: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := loadDefaultCategory(ctx, tx, &registration); err != nil {
		return err
	}
	writeContext := effects.WithBeforeCommitNotifier(ctx, worker.notifier)
	transactionID, created, err := worker.writeRegistration(ctx, tx, writeContext, message, registration)
	if err != nil || !created {
		return err
	}
	if err := worker.repository.MarkImportCompletedInTransaction(ctx, tx, message.ImportID, transactionID, registration.transactionType); err != nil {
		if errors.Is(err, ErrImportStateChanged) {
			return nil
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit Gmail transaction and import state: %w", err)
	}
	worker.logger.InfoContext(ctx, "Gmail import created a transaction", "import_id", message.ImportID, "transaction_type", registration.transactionType)
	return nil
}

func prepareTransactionRegistration(now time.Time, message ImportMessage, user User, parsed ParsedEmailTransaction) transactionRegistration {
	date := time.Now().UTC().Format(time.DateOnly)
	if parsed.Date != nil {
		date = *parsed.Date
	} else if location, err := timex.LoadBusinessLocation(); err == nil {
		date = now.In(location).Format(time.DateOnly)
	}
	language := strings.ToLower(strings.TrimSpace(user.Language))
	if language != "en" {
		language = "es"
	}
	kind, transactionType := "expense", "EXPENSE"
	if parsed.Type == "INCOME" {
		kind, transactionType = "income", "INCOME"
	}
	return transactionRegistration{input: FinancialTransactionInput{Title: parsed.Title, Amount: parsed.Amount, Date: date,
		WalletID: message.WalletID, Source: "gmail", Language: language}, kind: kind, transactionType: transactionType}
}

func loadDefaultCategory(ctx context.Context, tx idempotency.Transaction, registration *transactionRegistration) error {
	var categoryID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM categories WHERE lower(name)='other' AND type=$1
		ORDER BY system_defined DESC,created_at ASC,id ASC LIMIT 1`, registration.transactionType).Scan(&categoryID); err != nil {
		return fmt.Errorf("load default Gmail transaction category: %w", err)
	}
	description, err := i18n.Message("gmail.expense.description", registration.input.Language)
	if err != nil {
		return fmt.Errorf("resolve Gmail transaction description: %w", err)
	}
	registration.input.Description, registration.input.CategoryID = &description, &categoryID
	return nil
}

func (worker *ImportWorker) writeRegistration(ctx context.Context, tx idempotency.Transaction, writeContext context.Context,
	message ImportMessage, registration transactionRegistration) (string, bool, error) {
	created, err := worker.writer.Create(writeContext, tx, message.UserID, registration.input, registration.kind)
	if err != nil {
		var apiError *httpx.APIError
		if errors.As(err, &apiError) && apiError.StatusCode() >= http.StatusBadRequest && apiError.StatusCode() < http.StatusInternalServerError {
			return "", false, worker.fail(ctx, message.ImportID, "TRANSACTION_REJECTED", err)
		}
		return "", false, fmt.Errorf("create Gmail transaction: %w", err)
	}
	err = worker.createRegistrationNotification(ctx, tx, registrationNotificationInput{
		userID: message.UserID, transactionID: created.ID, transactionType: registration.transactionType, language: registration.input.Language,
	})
	return created.ID, true, err
}

func (worker *ImportWorker) createRegistrationNotification(ctx context.Context, tx idempotency.Transaction, input registrationNotificationInput) error {
	keySuffix, titleKey, messageKey := "Expense", "notification.gmailExpense.title", "notification.gmailExpense.message"
	title := "Gasto registrado"
	message := "Se registró un gasto automáticamente desde Gmail."
	if input.transactionType == "INCOME" {
		keySuffix, titleKey, messageKey = "Income", "notification.gmailIncome.title", "notification.gmailIncome.message"
		title, message = "Ingreso registrado", "Se registró un ingreso automáticamente desde Gmail."
	}
	if localized, err := i18n.Message(titleKey, input.language); err == nil {
		title = localized
	}
	if localized, err := i18n.Message(messageKey, input.language); err == nil {
		message = localized
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notifications(id,user_id,type,title,message,"read",created_at,reference_id)
		VALUES(gen_random_uuid(),$1::uuid,$2,$3,$4,false,now(),$5::uuid)`,
		input.userID, strings.ToUpper(keySuffix)+"_REGISTERED", title, message, input.transactionID); err != nil {
		return fmt.Errorf("create Gmail transaction notification: %w", err)
	}
	return nil
}
