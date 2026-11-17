// Command local-init provisions development infrastructure only.
package main

import (
	"context"
	"errors"
	"log"
	"time"

	sdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	platformaws "github.com/imano-project/backend/internal/platform/aws"
	"github.com/imano-project/backend/internal/platform/config"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg := config.Load()
	if cfg.DynamoDBEndpoint == "" || cfg.S3Endpoint == "" {
		return errors.New("local-init requires DYNAMODB_ENDPOINT and S3_ENDPOINT")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	clients, err := platformaws.New(ctx, cfg)
	if err != nil {
		return err
	}
	// Retry because Compose start order does not guarantee service readiness.
	for _, table := range []string{cfg.HistoryTable, cfg.AnalysisTable, cfg.AppTable} {
		err = retry(ctx, func() error {
			_, err := clients.DynamoDB.CreateTable(ctx, &dynamodb.CreateTableInput{
				TableName: sdk.String(table), BillingMode: types.BillingModePayPerRequest,
				AttributeDefinitions: []types.AttributeDefinition{
					{AttributeName: sdk.String("PK"), AttributeType: types.ScalarAttributeTypeS},
					{AttributeName: sdk.String("SK"), AttributeType: types.ScalarAttributeTypeS},
				},
				KeySchema: []types.KeySchemaElement{
					{AttributeName: sdk.String("PK"), KeyType: types.KeyTypeHash},
					{AttributeName: sdk.String("SK"), KeyType: types.KeyTypeRange},
				},
			})
			var exists *types.ResourceInUseException
			if errors.As(err, &exists) {
				return nil
			}
			return err
		})
		if err != nil {
			return err
		}
		if err := dynamodb.NewTableExistsWaiter(clients.DynamoDB).Wait(ctx,
			&dynamodb.DescribeTableInput{TableName: sdk.String(table)}, 30*time.Second); err != nil {
			return err
		}
		log.Printf("table ready: %s", table)
	}
	err = retry(ctx, func() error {
		_, err := clients.S3.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: sdk.String(cfg.Bucket)})
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && apiErr.ErrorCode() == "BucketAlreadyOwnedByYou" {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	log.Printf("bucket ready: %s", cfg.Bucket)
	return nil
}

func retry(ctx context.Context, fn func() error) error {
	for {
		err := fn()
		if err == nil {
			return nil
		}
		log.Printf("initialization retry: %v", err)
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(2 * time.Second):
		}
	}
}
