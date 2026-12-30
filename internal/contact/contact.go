package contact

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf16"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

// Message is the validated contact form content sent by the user.
type Message struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// Sender delivers a validated contact message.
type Sender interface {
	SendContact(context.Context, string, string, string, string) error
}

// Handler validates and dispatches public contact requests.
type Handler struct {
	sender     Sender
	dispatcher apigw.Dispatcher
}

// NewHandler constructs the contact request handler.
func NewHandler(sender Sender, logger *slog.Logger) *Handler {
	handler := &Handler{sender: sender}
	handler.dispatcher = apigw.Dispatcher{Domain: "contact", Logger: logger, Routes: map[string]apigw.Route{
		"POST /api/v1/contact": {NoContent: true, NoContentStatusCode: http.StatusAccepted, Handle: handler.send},
	}}
	return handler
}

// Handle validates and sends a contact request.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) send(ctx context.Context, request apigw.Request, _ apigw.Identity) (any, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.BadRequestError(err)
		}
		body = decoded
	}
	var message Message
	if err := json.Unmarshal(body, &message); err != nil {
		return nil, httpx.BadRequestError(err)
	}
	message.Name = strings.TrimSpace(message.Name)
	message.Email = strings.TrimSpace(message.Email)
	message.Subject = strings.TrimSpace(message.Subject)
	message.Message = strings.TrimSpace(message.Message)
	if err := validate(message); err != nil {
		return nil, err
	}
	if handler.sender == nil {
		return nil, httpx.InternalError("send contact message", fmt.Errorf("contact email sender is not configured"))
	}
	if err := handler.sender.SendContact(ctx, message.Name, message.Email, message.Subject, message.Message); err != nil {
		return nil, httpx.InternalError("send contact message", err)
	}
	return nil, nil
}

func validate(message Message) error {
	fieldErrors := make([]map[string]string, 0, 4)
	add := func(field, code, text string) {
		fieldErrors = append(fieldErrors, map[string]string{"field": field, "code": code, "message": text})
	}
	if message.Name == "" {
		add("name", "NotBlank", "must not be blank")
	} else if javaLength(message.Name) > 100 {
		add("name", "Size", "size must be between 0 and 100")
	}
	if message.Email == "" {
		add("email", "NotBlank", "must not be blank")
	} else if len(message.Email) > 254 || !validEmail(message.Email) {
		add("email", "Email", "must be a well-formed email address")
	}
	if message.Subject == "" {
		add("subject", "NotBlank", "must not be blank")
	} else if javaLength(message.Subject) > 150 {
		add("subject", "Size", "size must be between 0 and 150")
	}
	if message.Message == "" {
		add("message", "NotBlank", "must not be blank")
	} else if javaLength(message.Message) > 5000 {
		add("message", "Size", "size must be between 0 and 5000")
	}
	if len(fieldErrors) == 0 {
		return nil
	}
	return httpx.ValidationFailure("Validation failed.", fieldErrors)
}

func javaLength(value string) int {
	return len(utf16.Encode([]rune(value)))
}

func validEmail(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && strings.Contains(value, "@")
}
