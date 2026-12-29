package gmail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"
)

// Service implements Gmail integration and message synchronization behavior.
type Service struct {
	repository Repository
	oauth      *OAuthClient
	google     GoogleAPI
	queue      MessageQueue
	logger     *slog.Logger
	parse      func(string) *ParsedEmailTransaction
	clock      func() time.Time
}

// NewService constructs the Gmail service from its persistence and provider ports.
func NewService(repository Repository, oauth *OAuthClient, google GoogleAPI, queue MessageQueue, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repository: repository, oauth: oauth, google: google, queue: queue, logger: logger, parse: ParseEmailTransaction, clock: time.Now}
}

// Status returns the current Gmail connection state for a user.
func (service *Service) Status(ctx context.Context, userID string) (Status, error) {
	return service.repository.Status(ctx, userID)
}

// Connect creates an OAuth authorization URL for a user.
func (service *Service) Connect(ctx context.Context, userID string) (string, error) {
	return service.oauth.AuthorizationURL(ctx, userID)
}

// Callback completes the provider OAuth flow and returns its redirect target.
func (service *Service) Callback(ctx context.Context, code, state string) (string, error) {
	return service.oauth.CompleteCallback(ctx, code, state)
}

// Imports lists Gmail import records belonging to a user.
func (service *Service) Imports(ctx context.Context, userID string) ([]Import, error) {
	return service.repository.Imports(ctx, userID)
}

// Disconnect revokes Gmail authorization and removes the user's integration.
func (service *Service) Disconnect(ctx context.Context, userID string) error {
	integration, found, err := service.repository.Integration(ctx, userID, "")
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	refreshToken, err := service.oauth.cipher.Decrypt(ctx, integration.EncryptedRefreshToken)
	if err != nil {
		return ErrAuthorizationInvalid
	}
	if err := service.oauth.Revoke(ctx, refreshToken); err != nil {
		return err
	}
	return service.repository.DeleteIntegration(ctx, userID)
}

// Sync discovers Gmail transactions and queues supported messages for import.
func (service *Service) Sync(ctx context.Context, userID string, request SyncRequest) (SyncResponse, error) {
	if request.LookbackDays < 1 || request.LookbackDays > 90 || request.MaxMessages < 1 || request.MaxMessages > 100 {
		return SyncResponse{}, ErrInvalidSyncRequest
	}
	walletID, err := service.resolveWallet(ctx, userID, request.WalletID)
	if err != nil {
		return SyncResponse{}, err
	}
	integration, accessToken, err := service.prepareSync(ctx, userID, walletID, request.DryRun)
	if err != nil {
		return SyncResponse{}, err
	}
	return service.scanMessages(ctx, userID, walletID, integration, accessToken, request)
}

func (service *Service) resolveWallet(ctx context.Context, userID, walletID string) (string, error) {
	if walletID == "" {
		var found bool
		var err error
		walletID, found, err = service.repository.DefaultWallet(ctx, userID)
		if err != nil {
			return "", err
		}
		if !found {
			return "", ErrWalletAccess
		}
	}
	if err := service.repository.RequireWallet(ctx, userID, walletID); err != nil {
		return "", err
	}
	return walletID, nil
}

func (service *Service) prepareSync(ctx context.Context, userID, walletID string, dryRun bool) (Integration, string, error) {
	integration, found, err := service.repository.Integration(ctx, userID, "")
	if err != nil {
		return Integration{}, "", err
	}
	if !found || integration.Status != "CONNECTED" {
		return Integration{}, "", ErrConnectionRequired
	}
	accessToken, err := service.oauth.AccessToken(ctx, integration)
	if err != nil {
		return Integration{}, "", err
	}
	if !dryRun && (integration.WalletID == nil || *integration.WalletID != walletID) {
		if err := service.repository.SetIntegrationWallet(ctx, integration.ID, walletID); err != nil {
			return Integration{}, "", err
		}
	}
	return integration, accessToken, nil
}

func (service *Service) scanMessages(ctx context.Context, userID, walletID string, integration Integration, accessToken string, request SyncRequest) (SyncResponse, error) {
	messageIDs, err := service.google.ListMessageIDs(ctx, accessToken, request.LookbackDays, request.MaxMessages)
	if err != nil {
		return SyncResponse{}, fmt.Errorf("%w: %w", errProviderUnavailable, err)
	}
	response := SyncResponse{MessagesFound: len(messageIDs)}
	for _, messageID := range messageIDs {
		result, err := service.discoverMessage(ctx, userID, walletID, integration, accessToken, messageID, request.DryRun)
		if err != nil {
			response.PartialErrors++
			service.logger.WarnContext(ctx, "gmail message discovery failed", "error_type", fmt.Sprintf("%T", err))
			continue
		}
		response.CompatibleAttachments += result.compatible
		response.Duplicates += result.duplicates
		response.QueuedForProcessing += result.queued
	}
	return response, nil
}

type discoveryResult struct{ compatible, duplicates, queued int }

func (service *Service) discoverMessage(ctx context.Context, userID, walletID string, integration Integration, accessToken, messageID string, dryRun bool) (discoveryResult, error) {
	exists, err := service.repository.HasMessageImport(ctx, userID, messageID)
	if err != nil {
		return discoveryResult{}, err
	}
	if exists {
		return discoveryResult{duplicates: 1}, nil
	}
	attachments, err := service.google.ListAttachments(ctx, accessToken, messageID)
	if err != nil {
		return discoveryResult{}, err
	}
	eligible := eligibleAttachments(attachments)
	if len(eligible) > 0 {
		selected := eligible[0]
		return service.enqueue(ctx, ImportMessage{UserID: userID, WalletID: walletID, IntegrationID: integration.ID,
			MessageID: messageID, AttachmentID: selected.ID, MIMEType: selected.MIMEType}, dryRun)
	}
	parts, err := service.google.ListTextParts(ctx, accessToken, messageID)
	if err != nil {
		return discoveryResult{}, err
	}
	for _, part := range parts {
		if part.Size <= 0 || part.Size > 128*1024 || !service.isTransactionEmail(part.Preview) {
			continue
		}
		return service.enqueue(ctx, ImportMessage{UserID: userID, WalletID: walletID, IntegrationID: integration.ID,
			MessageID: messageID, AttachmentID: part.PartID, MIMEType: part.MIMEType}, dryRun)
	}
	return discoveryResult{}, nil
}

func (service *Service) enqueue(ctx context.Context, message ImportMessage, dryRun bool) (discoveryResult, error) {
	if dryRun {
		return discoveryResult{compatible: 1}, nil
	}
	importID, created, err := service.repository.CreateImport(ctx, message)
	if err != nil {
		return discoveryResult{}, err
	}
	if !created {
		return discoveryResult{duplicates: 1}, nil
	}
	message.ImportID = importID
	if service.queue == nil {
		_ = service.repository.DeleteImport(ctx, importID)
		return discoveryResult{}, fmt.Errorf("gmail import queue is not configured")
	}
	if err := service.queue.Send(ctx, message); err != nil {
		if cleanupErr := service.repository.DeleteImport(ctx, importID); cleanupErr != nil {
			return discoveryResult{}, errors.Join(err, cleanupErr)
		}
		return discoveryResult{}, err
	}
	return discoveryResult{compatible: 1, queued: 1}, nil
}

func (service *Service) isTransactionEmail(body string) bool {
	return service.parse(body) != nil
}

func eligibleAttachments(attachments []Attachment) []Attachment {
	eligible := make([]Attachment, 0, len(attachments))
	for _, attachment := range attachments {
		mimeType := strings.ToLower(attachment.MIMEType)
		if (mimeType == "application/pdf" || mimeType == "image/jpeg" || mimeType == "image/png") && attachment.Size > 0 && attachment.Size <= 10*1024*1024 {
			eligible = append(eligible, attachment)
		}
	}
	sort.SliceStable(eligible, func(i, j int) bool {
		leftPDF := strings.EqualFold(eligible[i].MIMEType, "application/pdf")
		rightPDF := strings.EqualFold(eligible[j].MIMEType, "application/pdf")
		if leftPDF != rightPDF {
			return leftPDF
		}
		return eligible[i].Size > eligible[j].Size
	})
	return eligible
}

var (
	// ErrInvalidSyncRequest reports unsupported Gmail synchronization limits.
	ErrInvalidSyncRequest = errors.New("invalid gmail sync request")
	// ErrWalletAccess reports that the user cannot access the selected wallet.
	ErrWalletAccess        = errors.New("gmail wallet not found or access denied")
	errProviderUnavailable = errors.New("gmail provider unavailable")
)
