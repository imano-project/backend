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

func TestGoogleAccountTransferLocal(t *testing.T) {
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("set TEST_DYNAMODB_ENDPOINT to run against DynamoDB Local")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db := dynamodb.New(dynamodb.Options{Region: "ap-northeast-1", BaseEndpoint: aws.String(endpoint), Credentials: credentials.NewStaticCredentialsProvider("imanolocal", "imano-local-secret", "")})
	repo := NewCalendar(NewAnonymousUsers(db, "imano-app", "imano-users"), "imano-user-google-accounts")
	now := time.Now().UTC()
	old, other, current, sub, second := rand.Text(), rand.Text(), rand.Text(), rand.Text(), rand.Text()
	key := func(user, google string) map[string]types.AttributeValue {
		return map[string]types.AttributeValue{"userId": &types.AttributeValueMemberS{Value: user}, "googleSub": &types.AttributeValueMemberS{Value: google}}
	}
	cleanup := func(table string, k map[string]types.AttributeValue) {
		t.Cleanup(func() {
			c, done := context.WithTimeout(context.Background(), 5*time.Second)
			defer done()
			if _, err := db.DeleteItem(c, &dynamodb.DeleteItemInput{TableName: aws.String(table), Key: k}); err != nil {
				t.Error(err)
			}
		})
	}
	for _, google := range []string{sub, second} {
		cleanup(repo.tokensTable, googleOwnerKey(google))
		for _, user := range []string{old, other, current} {
			cleanup(repo.accountsTable, key(user, google))
		}
	}
	account := func(user, google, token string, at time.Time) model.UserGoogleAccount {
		return model.UserGoogleAccount{UserID: user, GoogleSub: google, RefreshToken: []byte(token), ConnectedAt: at, UpdatedAt: at}
	}
	read := func(user, google string) string {
		t.Helper()
		result, err := db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(repo.accountsTable), Key: key(user, google), ConsistentRead: aws.Bool(true)})
		if err != nil {
			t.Fatal(err)
		}
		if result.Item == nil {
			return ""
		}
		var a model.UserGoogleAccount
		if err := attributevalue.UnmarshalMap(result.Item, &a); err != nil || len(a.RefreshToken) == 0 {
			t.Fatal("invalid account", err)
		}
		return string(a.RefreshToken)
	}
	// 逆引き導入前に同じ Google アカウントが複数のユーザーに残っているケース。
	for _, id := range []string{old, other} {
		item, err := attributevalue.MarshalMap(account(id, sub, "stale", now))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(repo.accountsTable), Item: item}); err != nil {
			t.Fatal(err)
		}
	}
	save := func(a model.UserGoogleAccount) {
		t.Helper()
		at, err := repo.SaveGoogleAccount(ctx, a)
		if err != nil || !at.Equal(a.ConnectedAt) {
			t.Fatalf("save: %v %v", at, err)
		}
	}
	save(account(current, sub, "new", now.Add(time.Minute)))
	save(account(current, second, "independent", now))
	if read(old, sub) != "" || read(other, sub) != "" || read(current, sub) != "new" {
		t.Fatal("legacy duplicate remained")
	}
	if _, err := repo.SaveGoogleAccount(ctx, account(old, sub, "", now)); err == nil || read(current, sub) != "new" {
		t.Fatal("invalid transfer removed previous token")
	}
	save(account(old, sub, "reinstalled", now.Add(2*time.Minute)))
	if read(current, sub) != "" || read(old, sub) != "reinstalled" || read(current, second) != "independent" {
		t.Fatal("incorrect account transfer")
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{current, other} {
		go func() {
			<-start
			_, err := repo.SaveGoogleAccount(ctx, account(id, sub, id, now.Add(3*time.Minute)))
			results <- err
		}()
	}
	close(start)
	first, last := <-results, <-results
	if first != nil && last != nil {
		t.Fatalf("both transfers failed: %v %v", first, last)
	}
	owner, err := db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(repo.tokensTable), Key: googleOwnerKey(sub), ConsistentRead: aws.Bool(true)})
	if err != nil {
		t.Fatal(err)
	}
	var saved googleOwner
	if err := attributevalue.UnmarshalMap(owner.Item, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.UserID != current && saved.UserID != other {
		t.Fatal("unexpected owner")
	}
	for _, id := range []string{old, current, other} {
		want := ""
		if id == saved.UserID {
			want = id
		}
		if read(id, sub) != want {
			t.Fatal("owner and stored token differ after concurrent transfers")
		}
	}
}
