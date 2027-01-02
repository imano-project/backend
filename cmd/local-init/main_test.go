package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestStateTTLLocal(t *testing.T) {
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("set TEST_DYNAMODB_ENDPOINT to run against DynamoDB Local")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db := dynamodb.New(dynamodb.Options{Region: "ap-northeast-1", BaseEndpoint: aws.String(endpoint), Credentials: credentials.NewStaticCredentialsProvider("imanolocal", "imano-local-secret", "")})
	const table = "imano-app"
	for range 2 {
		if err := ensureStateTTL(ctx, db, table); err != nil {
			t.Fatal(err)
		}
	}
	result, err := db.DescribeTimeToLive(ctx, &dynamodb.DescribeTimeToLiveInput{TableName: aws.String(table)})
	if err != nil {
		t.Fatal(err)
	}
	ttl := result.TimeToLiveDescription
	if ttl == nil || aws.ToString(ttl.AttributeName) != "expiresAt" || (ttl.TimeToLiveStatus != types.TimeToLiveStatusEnabled && ttl.TimeToLiveStatus != types.TimeToLiveStatusEnabling) {
		t.Fatal("expiresAt TTL was not enabled")
	}
}
