package aws

import (
	"context"

	sdk "github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/imano-project/backend/internal/platform/config"
)

type Clients struct {
	DynamoDB *dynamodb.Client
	S3       *s3.Client
}

// New uses AWS_REGION and the default credential chain, including the Lambda role.
// Local endpoints are opt-in; credentials are never hardcoded here.
func New(ctx context.Context, cfg config.Config) (Clients, error) {
	base, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return Clients{}, err
	}
	return Clients{
		DynamoDB: dynamodb.NewFromConfig(base, func(o *dynamodb.Options) {
			if cfg.DynamoDBEndpoint != "" {
				o.BaseEndpoint = sdk.String(cfg.DynamoDBEndpoint)
			}
		}),
		S3: s3.NewFromConfig(base, func(o *s3.Options) {
			if cfg.S3Endpoint != "" {
				o.BaseEndpoint = sdk.String(cfg.S3Endpoint)
				o.UsePathStyle = true
			}
		}),
	}, nil
}
