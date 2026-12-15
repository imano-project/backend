package repository

import (
	"context"
	"crypto/rand"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/imano-project/backend/internal/app/model"
)

// TestAnonymousUsersDynamoDBLocal は実際の DynamoDB トランザクションで登録の整合性を確認する。
func TestAnonymousUsersDynamoDBLocal(t *testing.T) {
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("set TEST_DYNAMODB_ENDPOINT to run against DynamoDB Local")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db := dynamodb.New(dynamodb.Options{
		Region:       "ap-northeast-1",
		BaseEndpoint: aws.String(endpoint),
		Credentials:  credentials.NewStaticCredentialsProvider("imanolocal", "imano-local-secret", ""),
	})
	repo := NewAnonymousUsers(db, "imano-app", "imano-users")
	mapKey := func(hash string) map[string]types.AttributeValue {
		return map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "AUTH_TOKEN#" + hash},
			"SK": &types.AttributeValueMemberS{Value: "USER"},
		}
	}
	userKey := func(id string) map[string]types.AttributeValue {
		return map[string]types.AttributeValue{"userId": &types.AttributeValueMemberS{Value: id}}
	}
	cleanup := func(t *testing.T, table string, key map[string]types.AttributeValue) {
		t.Cleanup(func() {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := db.DeleteItem(cleanupCtx, &dynamodb.DeleteItemInput{TableName: aws.String(table), Key: key}); err != nil {
				t.Error(err)
			}
		})
	}

	existingID, tokenHash, retryID := rand.Text(), rand.Text(), rand.Text()
	if _, err := db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(repo.usersTable), Item: userKey(existingID)}); err != nil {
		t.Fatal(err)
	}
	cleanup(t, repo.usersTable, userKey(existingID))
	cleanup(t, repo.usersTable, userKey(retryID))
	cleanup(t, repo.tokensTable, mapKey(tokenHash))
	now := time.Now().UTC()
	if err := repo.Create(ctx, model.User{ID: existingID, CreatedAt: now, UpdatedAt: now}, tokenHash); err == nil {
		t.Fatal("expected existing user to cancel transaction")
	}
	readToken := func() map[string]types.AttributeValue {
		t.Helper()
		result, err := db.GetItem(ctx, &dynamodb.GetItemInput{
			TableName: aws.String(repo.tokensTable), Key: mapKey(tokenHash), ConsistentRead: aws.Bool(true),
		})
		if err != nil {
			t.Fatal(err)
		}
		return result.Item
	}
	if len(readToken()) != 0 {
		t.Fatal("token was stored despite the failed transaction")
	}
	if err := repo.Create(ctx, model.User{ID: retryID, CreatedAt: now, UpdatedAt: now}, tokenHash); err != nil {
		t.Fatal(err)
	}
	owner, ok := readToken()[userIDAttribute].(*types.AttributeValueMemberS)
	if !ok || owner.Value != retryID {
		t.Fatal("token was not linked to the newly created user")
	}
}
