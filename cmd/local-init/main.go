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
	tables := []struct {
		name string
		pk   string
		sk   string
	}{
		{name: cfg.HistoryTable, pk: "PK", sk: "SK"},
		{name: cfg.AnalysisTable, pk: "PK", sk: "SK"},
		{name: cfg.AppTable, pk: "PK", sk: "SK"},
		{name: cfg.UsersTable, pk: "userId"},
		{name: cfg.UserGoogleAccountsTable, pk: "userId", sk: "googleSub"},
		{name: cfg.PlacesTable, pk: "userId", sk: "placeId"},
		{name: cfg.UserRulesTable, pk: "userId", sk: "ruleId"},
	}
	for _, table := range tables {
		input := &dynamodb.CreateTableInput{
			TableName:   sdk.String(table.name),
			BillingMode: types.BillingModePayPerRequest,
			AttributeDefinitions: []types.AttributeDefinition{
				{AttributeName: sdk.String(table.pk), AttributeType: types.ScalarAttributeTypeS},
			},
			KeySchema: []types.KeySchemaElement{
				{AttributeName: sdk.String(table.pk), KeyType: types.KeyTypeHash},
			},
		}
		if table.sk != "" {
			input.AttributeDefinitions = append(input.AttributeDefinitions,
				types.AttributeDefinition{AttributeName: sdk.String(table.sk), AttributeType: types.ScalarAttributeTypeS})
			input.KeySchema = append(input.KeySchema,
				types.KeySchemaElement{AttributeName: sdk.String(table.sk), KeyType: types.KeyTypeRange})
		}

		err = retry(ctx, func() error {
			_, err := clients.DynamoDB.CreateTable(ctx, input)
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
			&dynamodb.DescribeTableInput{TableName: input.TableName}, 30*time.Second); err != nil {
			return err
		}
		log.Printf("table ready: %s", table.name)
	}
	if err := ensureStateTTL(ctx, clients.DynamoDB, cfg.AppTable); err != nil {
		return err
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

func ensureStateTTL(ctx context.Context, db *dynamodb.Client, table string) error {
	const attribute = "expiresAt"
	result, err := db.DescribeTimeToLive(ctx, &dynamodb.DescribeTimeToLiveInput{TableName: sdk.String(table)})
	if err != nil {
		return err
	}
	ttl := result.TimeToLiveDescription
	if ttl == nil {
		return errors.New("missing TTL description for app table")
	}
	switch ttl.TimeToLiveStatus {
	case types.TimeToLiveStatusEnabled, types.TimeToLiveStatusEnabling:
		if sdk.ToString(ttl.AttributeName) != attribute {
			return errors.New("app table TTL already uses another attribute")
		}
		return nil
	case types.TimeToLiveStatusDisabled:
		_, err = db.UpdateTimeToLive(ctx, &dynamodb.UpdateTimeToLiveInput{TableName: sdk.String(table), TimeToLiveSpecification: &types.TimeToLiveSpecification{AttributeName: sdk.String(attribute), Enabled: sdk.Bool(true)}})
		return err
	default:
		return errors.New("app table TTL is transitioning; retry initialization later")
	}
}
