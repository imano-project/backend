package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/imano-project/backend/internal/app/model"
)

const userIDAttribute = "userId"

type AnonymousUsers struct {
	db                 *dynamodb.Client
	installationsTable string
	usersTable         string
}

// NewAnonymousUsers は DynamoDB クライアントとテーブル名を受け取り、匿名ユーザー用のリポジトリを作る。
func NewAnonymousUsers(db *dynamodb.Client, installationsTable, usersTable string) *AnonymousUsers {
	return &AnonymousUsers{db: db, installationsTable: installationsTable, usersTable: usersTable}
}

// GetOrCreate は端末の既存 ID を返すか、端末の紐づけとユーザーを同時に作成する。
func (r *AnonymousUsers) GetOrCreate(ctx context.Context, installationHash string, generateUserID func() string) (string, error) {
	key := map[string]types.AttributeValue{
		"PK": &types.AttributeValueMemberS{Value: "INSTALLATION#" + installationHash},
		"SK": &types.AttributeValueMemberS{Value: "USER"},
	}
	userID, err := r.findUserID(ctx, key)
	if err != nil {
		return "", err
	}
	if userID != "" {
		return r.restoreUser(ctx, userID)
	}

	newUserID := generateUserID()
	now := time.Now().UTC()

	installation := map[string]types.AttributeValue{
		"PK":      key["PK"],
		"SK":      key["SK"],
		"user_id": &types.AttributeValueMemberS{Value: newUserID},
	}
	item, err := attributevalue.MarshalMap(model.User{ID: newUserID, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return "", fmt.Errorf("marshal anonymous user: %w", err)
	}
	input := &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName:           aws.String(r.installationsTable),
				Item:                installation,
				ConditionExpression: aws.String("attribute_not_exists(PK)"),
			}},
			{Put: &types.Put{
				TableName:           aws.String(r.usersTable),
				Item:                item,
				ConditionExpression: aws.String("attribute_not_exists(" + userIDAttribute + ")"),
			}},
		},
	}

	// 同時登録で書き込みが競合した場合は、先に確定した紐づけを読み直す。
	const maxAttempts = 5
	for attempt := 0; ; attempt++ {
		_, err = r.db.TransactWriteItems(ctx, input)
		if err == nil {
			return newUserID, nil
		}

		var canceled *types.TransactionCanceledException
		if !errors.As(err, &canceled) {
			return "", fmt.Errorf("create anonymous user transaction: %w", err)
		}
		userID, readErr := r.findUserID(ctx, key)
		if readErr != nil {
			return "", readErr
		}
		if userID != "" {
			return r.restoreUser(ctx, userID)
		}
		if attempt == maxAttempts-1 || !hasTransactionConflict(canceled) {
			return "", fmt.Errorf("create anonymous user transaction: %w", err)
		}

		timer := time.NewTimer(10 * time.Millisecond << attempt)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
}

// findUserID は確定済みの端末の紐づけを強い整合性で読み取る。
func (r *AnonymousUsers) findUserID(ctx context.Context, key map[string]types.AttributeValue) (string, error) {
	result, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName:      aws.String(r.installationsTable),
		Key:            key,
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return "", fmt.Errorf("read anonymous user mapping: %w", err)
	}
	if len(result.Item) == 0 {
		return "", nil
	}
	id, ok := result.Item["user_id"].(*types.AttributeValueMemberS)
	if !ok || id.Value == "" {
		return "", errors.New("anonymous user record has no user ID")
	}
	return id.Value, nil
}

// hasTransactionConflict はトランザクションのキャンセル理由に書き込み競合があるかを確認する。
func hasTransactionConflict(err *types.TransactionCanceledException) bool {
	for _, reason := range err.CancellationReasons {
		if aws.ToString(reason.Code) == "TransactionConflict" {
			return true
		}
	}
	return false
}

// restoreUser は既存ユーザーを読み取り、旧実装で紐づけだけが残った場合に同じ ID で補う。
func (r *AnonymousUsers) restoreUser(ctx context.Context, userID string) (string, error) {
	result, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.usersTable),
		Key: map[string]types.AttributeValue{
			userIDAttribute: &types.AttributeValueMemberS{Value: userID},
		},
		ProjectionExpression: aws.String(userIDAttribute),
		ConsistentRead:       aws.Bool(true),
	})
	if err != nil {
		return "", fmt.Errorf("read anonymous user: %w", err)
	}
	if len(result.Item) != 0 {
		return userID, nil
	}

	now := time.Now().UTC()
	user := model.User{ID: userID, CreatedAt: now, UpdatedAt: now}
	if err := r.ensureUser(ctx, user); err != nil {
		return "", fmt.Errorf("save anonymous user: %w", err)
	}
	return userID, nil
}

// ensureUser はユーザーレコードが存在しない場合に作成する。
func (r *AnonymousUsers) ensureUser(ctx context.Context, user model.User) error {
	item, err := attributevalue.MarshalMap(user)
	if err != nil {
		return fmt.Errorf("marshal anonymous user: %w", err)
	}
	// TODO(App Attest): 検証済みの鍵情報を保存し、アサーション検証後の
	// 署名カウンターは条件付き更新で進める。
	_, err = r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.usersTable),
		ConditionExpression: aws.String("attribute_not_exists(" + userIDAttribute + ")"),
		Item:                item,
	})
	var exists *types.ConditionalCheckFailedException
	if errors.As(err, &exists) {
		return nil
	}
	return err
}
