package secrets

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

// ParameterGetter is the public type used by this package.
type ParameterGetter interface {
	GetParameter(context.Context, *ssm.GetParameterInput, ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

var cache sync.Map

// Value performs the corresponding operation for this package.
func Value(_ context.Context, environmentName, parameterName string) (string, error) {
	if value := os.Getenv(environmentName); value != "" {
		return value, nil
	}
	if os.Getenv(parameterName) == "" {
		return "", fmt.Errorf("%s or %s must be set", environmentName, parameterName)
	}
	return "ssm:" + os.Getenv(parameterName), nil
}

// Resolve performs the corresponding operation for this package.
func Resolve(ctx context.Context, client ParameterGetter, value string) (string, error) {
	const prefix = "ssm:"
	if len(value) < len(prefix) || value[:len(prefix)] != prefix {
		return value, nil
	}
	name := value[len(prefix):]
	if cached, ok := cache.Load(name); ok {
		return cached.(string), nil
	}

	output, err := client.GetParameter(ctx, &ssm.GetParameterInput{
		Name:           &name,
		WithDecryption: boolPointer(true),
	})
	if err != nil {
		return "", fmt.Errorf("get SSM parameter %q: %w", name, err)
	}
	if output.Parameter == nil || output.Parameter.Type != types.ParameterTypeSecureString ||
		output.Parameter.Value == nil || *output.Parameter.Value == "" {
		return "", fmt.Errorf("SSM parameter %q must be a non-empty SecureString", name)
	}
	cache.Store(name, *output.Parameter.Value)
	return *output.Parameter.Value, nil
}

func boolPointer(value bool) *bool {
	return &value
}
