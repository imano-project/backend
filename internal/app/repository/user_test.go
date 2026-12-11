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
			"PK": &types.AttributeValueMemberS{Value: "INSTALLATION#" + hash},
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
	t.Run("rollback and retry", func(t *testing.T) {
		existingID, failedHash, retryID := rand.Text(), rand.Text(), rand.Text()
		if _, err := db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(repo.usersTable), Item: userKey(existingID)}); err != nil {
			t.Fatal(err)
		}
		cleanup(t, repo.usersTable, userKey(existingID))
		cleanup(t, repo.installationsTable, mapKey(failedHash))
		if _, err := repo.GetOrCreate(ctx, failedHash, func() string { return existingID }); err == nil {
			t.Fatal("expected existing user to cancel transaction")
		}
		if id, err := repo.findUserID(ctx, mapKey(failedHash)); id != "" || err != nil {
			t.Fatalf("found mapping after failed transaction: id=%q err=%v", id, err)
		}
		cleanup(t, repo.usersTable, userKey(retryID))
		if id, err := repo.GetOrCreate(ctx, failedHash, func() string { return retryID }); id != retryID || err != nil {
			t.Fatalf("retry after rollback: id=%q err=%v", id, err)
		}
		if id, err := repo.GetOrCreate(ctx, failedHash, unexpectedIDGeneration(t)); id != retryID || err != nil {
			t.Fatalf("repeat after retry: id=%q err=%v", id, err)
		}
	})
	t.Run("repair legacy mapping", func(t *testing.T) {
		legacyID, legacyHash := rand.Text(), rand.Text()
		item := mapKey(legacyHash)
		item["user_id"] = &types.AttributeValueMemberS{Value: legacyID}
		if _, err := db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(repo.installationsTable), Item: item}); err != nil {
			t.Fatal(err)
		}
		cleanup(t, repo.installationsTable, mapKey(legacyHash))
		cleanup(t, repo.usersTable, userKey(legacyID))
		if id, err := repo.GetOrCreate(ctx, legacyHash, unexpectedIDGeneration(t)); id != legacyID || err != nil {
			t.Fatalf("legacy repair: id=%q err=%v", id, err)
		}
		user, err := db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(repo.usersTable), Key: userKey(legacyID), ConsistentRead: aws.Bool(true)})
		if err != nil || len(user.Item) == 0 {
			t.Fatalf("legacy user was not restored: %v", err)
		}

	})
	t.Run("concurrent registration", func(t *testing.T) {
		hash := rand.Text()
		cleanup(t, repo.installationsTable, mapKey(hash))
		type registration struct {
			id  string
			err error
		}
		results := make(chan registration, 16)
		start := make(chan struct{})
		for i := 0; i < cap(results); i++ {
			go func() {
				<-start
				id, err := repo.GetOrCreate(ctx, hash, rand.Text)
				results <- registration{id, err}
			}()
		}
		close(start)
		var winner string
		for i := 0; i < cap(results); i++ {
			result := <-results
			if result.err != nil || result.id == "" {
				t.Errorf("concurrent registration: %+v", result)
				continue
			}
			if winner == "" {
				winner = result.id
				cleanup(t, repo.usersTable, userKey(winner))
			}
			if result.id != winner {
				t.Errorf("expected same ID, got %s and %s", winner, result.id)
			}
		}
		if id, err := repo.findUserID(ctx, mapKey(hash)); id != winner || err != nil {
			t.Fatalf("stored mapping: id=%q err=%v, want %q", id, err, winner)
		}
	})
}

// unexpectedIDGeneration は登録済みの端末に対する新規 ID の生成を検出する。
func unexpectedIDGeneration(t *testing.T) func() string {
	t.Helper()
	return func() string {
		t.Fatal("generated a new ID for an existing installation")
		return ""
	}
}
