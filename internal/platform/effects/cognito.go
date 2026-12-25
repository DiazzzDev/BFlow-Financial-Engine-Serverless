package effects

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

var ErrLocalPasswordNotAllowed = errors.New("local password is allowed only for external provider users")

type cognitoClient interface {
	AdminDeleteUser(context.Context, *cognitoidentityprovider.AdminDeleteUserInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminDeleteUserOutput, error)
	AdminGetUser(context.Context, *cognitoidentityprovider.AdminGetUserInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminGetUserOutput, error)
	AdminSetUserPassword(context.Context, *cognitoidentityprovider.AdminSetUserPasswordInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.AdminSetUserPasswordOutput, error)
}

type CognitoAdapter struct {
	client cognitoClient
	poolID string
}

func NewCognitoAdapter(client cognitoClient, poolID string) *CognitoAdapter {
	return &CognitoAdapter{client: client, poolID: poolID}
}

func (adapter *CognitoAdapter) DeleteUser(ctx context.Context, subject string) error {
	if subject == "" {
		return nil
	}
	_, err := adapter.client.AdminDeleteUser(ctx, &cognitoidentityprovider.AdminDeleteUserInput{
		UserPoolId: aws.String(adapter.poolID), Username: aws.String(subject),
	})
	var notFound *types.UserNotFoundException
	if errors.As(err, &notFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete Cognito user: %w", err)
	}
	return nil
}

func (adapter *CognitoAdapter) SetPermanentPassword(ctx context.Context, subject, password string) error {
	user, err := adapter.client.AdminGetUser(ctx, &cognitoidentityprovider.AdminGetUserInput{
		UserPoolId: aws.String(adapter.poolID), Username: aws.String(subject),
	})
	if err != nil {
		return fmt.Errorf("get Cognito user: %w", err)
	}
	if user.UserStatus != types.UserStatusTypeExternalProvider {
		return ErrLocalPasswordNotAllowed
	}
	_, err = adapter.client.AdminSetUserPassword(ctx, &cognitoidentityprovider.AdminSetUserPasswordInput{
		UserPoolId: aws.String(adapter.poolID), Username: aws.String(subject),
		Password: aws.String(password), Permanent: true,
	})
	if err != nil {
		return fmt.Errorf("set Cognito password: %w", err)
	}
	return nil
}
