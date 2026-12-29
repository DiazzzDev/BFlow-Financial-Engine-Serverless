package effects

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/smithy-go"
)

var (
	// ErrCognitoSessionInvalid indicates that Cognito rejected the refresh token.
	ErrCognitoSessionInvalid = errors.New("cognito session is invalid")
	// ErrCognitoSessionUnavailable indicates that Cognito could not be reached.
	ErrCognitoSessionUnavailable = errors.New("cognito session service is unavailable")
)

type cognitoSessionClient interface {
	GetTokensFromRefreshToken(context.Context, *cognitoidentityprovider.GetTokensFromRefreshTokenInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetTokensFromRefreshTokenOutput, error)
	RevokeToken(context.Context, *cognitoidentityprovider.RevokeTokenInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.RevokeTokenOutput, error)
}

// CognitoSessionAdapter implements the session port with Cognito's user-pool API.
type CognitoSessionAdapter struct {
	client cognitoSessionClient
}

// NewCognitoSessionAdapter constructs a Cognito session adapter.
func NewCognitoSessionAdapter(client cognitoSessionClient) *CognitoSessionAdapter {
	return &CognitoSessionAdapter{client: client}
}

// RefreshSession exchanges a refresh token for a new token set.
func (adapter *CognitoSessionAdapter) RefreshSession(
	ctx context.Context,
	clientID, refreshToken string,
) (SessionTokens, error) {
	output, err := adapter.client.GetTokensFromRefreshToken(ctx, &cognitoidentityprovider.GetTokensFromRefreshTokenInput{
		ClientId: aws.String(clientID), RefreshToken: aws.String(refreshToken),
	})
	if err != nil {
		return SessionTokens{}, classifyCognitoSessionError(err)
	}
	if output == nil || output.AuthenticationResult == nil {
		return SessionTokens{}, fmt.Errorf("%w: Cognito returned no authentication result", ErrCognitoSessionInvalid)
	}
	result := output.AuthenticationResult
	return SessionTokens{
		AccessToken: aws.ToString(result.AccessToken), IDToken: aws.ToString(result.IdToken),
		RefreshToken: aws.ToString(result.RefreshToken), ExpiresIn: result.ExpiresIn, HasExpiry: true,
	}, nil
}

// RevokeSession revokes a refresh token for the configured app client.
func (adapter *CognitoSessionAdapter) RevokeSession(
	ctx context.Context,
	clientID, refreshToken string,
) error {
	_, err := adapter.client.RevokeToken(ctx, &cognitoidentityprovider.RevokeTokenInput{
		ClientId: aws.String(clientID), Token: aws.String(refreshToken),
	})
	if err != nil {
		return fmt.Errorf("revoke Cognito refresh token: %w", err)
	}
	return nil
}

func classifyCognitoSessionError(err error) error {
	var apiError smithy.APIError
	if !errors.As(err, &apiError) {
		return fmt.Errorf("%w: %w", ErrCognitoSessionUnavailable, err)
	}
	var statusError interface{ HTTPStatusCode() int }
	if errors.As(err, &statusError) && (statusError.HTTPStatusCode() == 429 || statusError.HTTPStatusCode() >= 500) {
		return fmt.Errorf("%w: %w", ErrCognitoSessionUnavailable, err)
	}
	switch apiError.ErrorCode() {
	case "TooManyRequestsException", "InternalErrorException", "ServiceUnavailableException":
		return fmt.Errorf("%w: %w", ErrCognitoSessionUnavailable, err)
	default:
		return fmt.Errorf("%w: %w", ErrCognitoSessionInvalid, err)
	}
}
