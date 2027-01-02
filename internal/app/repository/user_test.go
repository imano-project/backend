package repository

import (
	"context"
	"crypto/rand"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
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

	t.Run("calendar state", func(t *testing.T) {
		id, err := repo.UserIDByTokenHash(ctx, tokenHash)
		if err != nil || id != retryID {
			t.Fatalf("token lookup: %q, %v", id, err)
		}
		calendar := NewCalendar(repo, "imano-user-google-accounts")
		state := rand.Text()
		key := map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "CALENDAR_STATE#" + state},
			"SK": &types.AttributeValueMemberS{Value: "USER"},
		}
		expires := now.Add(10 * time.Minute)
		if err := calendar.SaveCalendarState(ctx, state, id, "verifier", expires); err != nil {
			t.Fatal(err)
		}
		cleanup(t, repo.tokensTable, key)
		result, err := db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(repo.tokensTable), Key: key, ConsistentRead: aws.Bool(true)})
		if err != nil {
			t.Fatal(err)
		}
		var stored struct {
			UserID    string `dynamodbav:"userId"`
			ExpiresAt int64  `dynamodbav:"expiresAt"`
		}
		if err := attributevalue.UnmarshalMap(result.Item, &stored); err != nil || stored.UserID != id || stored.ExpiresAt != expires.Unix() {
			t.Fatalf("stored state: %+v, %v", stored, err)
		}

		if got, err := calendar.ConsumeCalendarState(ctx, state, "other"); err != nil || got != "" {
			t.Fatal("wrong owner consumed state", err)
		}
		for _, want := range []string{"verifier", ""} {
			got, err := calendar.ConsumeCalendarState(ctx, state, id)
			if err != nil || got != want {
				t.Fatalf("consume: %q %v", got, err)
			}
		}
		if err := calendar.SaveCalendarState(ctx, state, id, "verifier", now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		if got, err := calendar.ConsumeCalendarState(ctx, state, id); err != nil || got != "" {
			t.Fatalf("expired: %q %v", got, err)
		}
		a := model.UserGoogleAccount{UserID: id, GoogleSub: rand.Text(), RefreshToken: []byte("encrypted"), ConnectedAt: now, UpdatedAt: now}
		accountKey := userKey(id)
		accountKey["googleSub"] = &types.AttributeValueMemberS{Value: a.GoogleSub}
		cleanup(t, calendar.accountsTable, accountKey)
		cleanup(t, repo.tokensTable, googleOwnerKey(a.GoogleSub))
		for i := 0; i < 2; i++ {
			a.ConnectedAt = now.Add(time.Duration(i) * time.Second)
			a.UpdatedAt = a.ConnectedAt
			a.RefreshToken = []byte{byte(i)}
			if connected, err := calendar.SaveGoogleAccount(ctx, a); err != nil || !connected.Equal(now) {
				t.Fatal(err)
			}
		}
		result, err = db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(calendar.accountsTable), Key: accountKey, ConsistentRead: aws.Bool(true)})
		if err != nil {
			t.Fatal(err)
		}
		var saved model.UserGoogleAccount
		if err := attributevalue.UnmarshalMap(result.Item, &saved); err != nil || !saved.ConnectedAt.Equal(now) || !saved.UpdatedAt.Equal(a.UpdatedAt) || string(saved.RefreshToken) != string(a.RefreshToken) {
			t.Fatal("wrong reconnected account", err)
		}
	})
}
