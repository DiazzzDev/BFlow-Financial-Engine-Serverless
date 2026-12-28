package main

import (
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/diazzzdev/bflow-serverless/internal/legal"
	"github.com/diazzzdev/bflow-serverless/internal/platform/logging"
)

func main() {
	lambda.Start(legal.NewHandler(logging.New()).Handle)
}
