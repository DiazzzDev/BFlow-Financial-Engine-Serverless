package gmail

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

const gmailAPIEndpoint = "https://gmail.googleapis.com/gmail/v1/users/me"

// GoogleAPIClient calls the Gmail REST API for message discovery and content.
type GoogleAPIClient struct {
	httpClient *http.Client
	baseURL    string
}

// NewGoogleAPIClient creates a Gmail API client with production defaults.
func NewGoogleAPIClient(client *http.Client, baseURL string) *GoogleAPIClient {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	if baseURL == "" {
		baseURL = gmailAPIEndpoint
	}
	return &GoogleAPIClient{httpClient: client, baseURL: strings.TrimRight(baseURL, "/")}
}

type messageList struct {
	Messages []struct {
		ID string `json:"id"`
	} `json:"messages"`
}

type gmailMessage struct {
	Payload *messagePart `json:"payload"`
}

type messagePart struct {
	PartID string        `json:"partId"`
	MIME   string        `json:"mimeType"`
	Name   string        `json:"filename"`
	Body   *messageBody  `json:"body"`
	Parts  []messagePart `json:"parts"`
}

type messageBody struct {
	AttachmentID string `json:"attachmentId"`
	Data         string `json:"data"`
	Size         int    `json:"size"`
}

// ListMessageIDs returns recent Gmail message IDs within the requested limit.
func (client *GoogleAPIClient) ListMessageIDs(ctx context.Context, accessToken string, lookbackDays, maxMessages int) ([]string, error) {
	query := url.Values{"q": {fmt.Sprintf("newer_than:%dd", lookbackDays)}, "maxResults": {fmt.Sprint(maxMessages)}}
	var result messageList
	if err := client.getJSON(ctx, accessToken, client.baseURL+"/messages?"+query.Encode(), &result); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(result.Messages))
	for _, message := range result.Messages {
		ids = append(ids, message.ID)
	}
	return ids, nil
}

// ListAttachments returns attachments for a Gmail message.
func (client *GoogleAPIClient) ListAttachments(ctx context.Context, accessToken, messageID string) ([]Attachment, error) {
	message, err := client.getMessage(ctx, accessToken, messageID)
	if err != nil {
		return nil, err
	}
	items := make([]Attachment, 0)
	collectAttachments(message.Payload, &items)
	return items, nil
}

// ListTextParts returns the preferred plain-text or HTML parts of a message.
func (client *GoogleAPIClient) ListTextParts(ctx context.Context, accessToken, messageID string) ([]TextPart, error) {
	message, err := client.getMessage(ctx, accessToken, messageID)
	if err != nil {
		return nil, err
	}
	parts := make([]TextPart, 0)
	collectTextParts(message.Payload, &parts)
	for _, part := range parts {
		if strings.EqualFold(part.MIMEType, "text/plain") {
			return []TextPart{part}, nil
		}
	}
	for _, part := range parts {
		if strings.EqualFold(part.MIMEType, "text/html") {
			return []TextPart{part}, nil
		}
	}
	return []TextPart{}, nil
}

// DownloadAttachment returns decoded attachment or message-part contents.
func (client *GoogleAPIClient) DownloadAttachment(ctx context.Context, accessToken, messageID, attachmentID string) ([]byte, error) {
	if strings.HasPrefix(attachmentID, "inline:") || strings.HasPrefix(attachmentID, "body:") {
		message, err := client.getMessage(ctx, accessToken, messageID)
		if err != nil {
			return nil, err
		}
		data := findPartData(message.Payload, strings.TrimPrefix(strings.TrimPrefix(attachmentID, "inline:"), "body:"))
		return decodeMessageData(data)
	}
	path := client.baseURL + "/messages/" + url.PathEscape(messageID) + "/attachments/" + url.PathEscape(attachmentID)
	var result struct {
		Data string `json:"data"`
	}
	if err := client.getJSON(ctx, accessToken, path, &result); err != nil {
		return nil, err
	}
	return decodeMessageData(result.Data)
}

func (client *GoogleAPIClient) getMessage(ctx context.Context, accessToken, messageID string) (gmailMessage, error) {
	var message gmailMessage
	path := client.baseURL + "/messages/" + url.PathEscape(messageID) + "?format=full"
	if err := client.getJSON(ctx, accessToken, path, &message); err != nil {
		return gmailMessage{}, err
	}
	return message, nil
}

func (client *GoogleAPIClient) getJSON(ctx context.Context, accessToken, endpoint string, output any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build Gmail request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := client.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send Gmail request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("gmail API returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(output); err != nil {
		return fmt.Errorf("decode Gmail response: %w", err)
	}
	return nil
}

func collectAttachments(part *messagePart, result *[]Attachment) {
	if part == nil {
		return
	}
	attachmentID := ""
	if part.Body != nil {
		attachmentID = part.Body.AttachmentID
		if attachmentID == "" && part.Body.Data != "" && part.PartID != "" {
			attachmentID = "inline:" + part.PartID
		}
	}
	if attachmentID != "" && strings.TrimSpace(part.Name) != "" {
		var size int64
		if part.Body != nil {
			size = int64(part.Body.Size)
		}
		*result = append(*result, Attachment{ID: attachmentID, MIMEType: part.MIME, Size: size})
	}
	for index := range part.Parts {
		collectAttachments(&part.Parts[index], result)
	}
}

func collectTextParts(part *messagePart, result *[]TextPart) {
	if part == nil {
		return
	}
	if part.Body != nil && part.Body.Data != "" && (strings.EqualFold(part.MIME, "text/plain") || strings.EqualFold(part.MIME, "text/html")) {
		data, err := decodeMessageData(part.Body.Data)
		if err == nil {
			partID := part.PartID
			if partID == "" {
				partID = "root"
			}
			*result = append(*result, TextPart{PartID: "body:" + partID, MIMEType: part.MIME, Size: len(data), Preview: string(data)})
			clear(data)
		}
	}
	for index := range part.Parts {
		collectTextParts(&part.Parts[index], result)
	}
}

func findPartData(part *messagePart, partID string) string {
	if part == nil {
		return ""
	}
	if part.PartID == partID || (partID == "root" && part.PartID == "") {
		if part.Body != nil {
			return part.Body.Data
		}
		return ""
	}
	for index := range part.Parts {
		if data := findPartData(&part.Parts[index], partID); data != "" {
			return data
		}
	}
	return ""
}

func decodeMessageData(data string) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(data)
	if err != nil {
		decoded, err = base64.URLEncoding.DecodeString(data)
	}
	if err != nil {
		return nil, fmt.Errorf("decode Gmail message data: %w", err)
	}
	return decoded, nil
}
