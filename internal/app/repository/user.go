package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/imano-project/backend/internal/app/model"
)

type AnonymousUsers struct {
	db                 *dynamodb.Client
	installationsTable string
	usersTable         string
}

// NewAnonymousUsers は DynamoDB クライアントとテーブル名を受け取り、匿名ユーザー用のリポジトリを作る。
func NewAnonymousUsers(db *dynamodb.Client, installationsTable, usersTable string) *AnonymousUsers {
	return &AnonymousUsers{db: db, installationsTable: installationsTable, usersTable: usersTable}
}

// GetOrCreate は端末に対応するユーザー ID を確保し、ユーザーレコードを用意して ID を返す。
func (r *AnonymousUsers) GetOrCreate(ctx context.Context, installationHash, newUserID string) (string, error) {
	userID, err := r.reserveUserID(ctx, installationHash, newUserID)
	if err != nil {
		return "", err
	}

	// Reuse the reserved ID if creating the user fails and the client retries.
	now := time.Now().UTC()
	user := model.User{ID: userID, CreatedAt: now, UpdatedAt: now}
	if err := r.ensureUser(ctx, user); err != nil {
		return "", fmt.Errorf("save anonymous user: %w", err)
	}
	return user.ID, nil
}

// reserveUserID は端末にユーザー ID を紐づけ、登録済みなら既存の ID を返す。
func (r *AnonymousUsers) reserveUserID(ctx context.Context, installationHash, newUserID string) (string, error) {
	// Keep the original user ID when requests are retried or run concurrently.
	result, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(r.installationsTable),
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "INSTALLATION#" + installationHash},
			"SK": &types.AttributeValueMemberS{Value: "USER"},
		},
		UpdateExpression: aws.String("SET user_id = if_not_exists(user_id, :id)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":id": &types.AttributeValueMemberS{Value: newUserID},
		},
		ReturnValues: types.ReturnValueAllNew,
	})
	if err != nil {
		return "", err
	}

	id, ok := result.Attributes["user_id"].(*types.AttributeValueMemberS)
	if !ok || id.Value == "" {
		return "", errors.New("anonymous user record has no user ID")
	}
	return id.Value, nil
}

// ensureUser はユーザーレコードが存在しない場合に作成する。
func (r *AnonymousUsers) ensureUser(ctx context.Context, user model.User) error {
	// TODO(App Attest): 検証済みの鍵情報を保存し、アサーション検証後の
	// 署名カウンターは条件付き更新で進める。
	_, err := r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.usersTable),
		ConditionExpression: aws.String("attribute_not_exists(userId)"),
		Item: map[string]types.AttributeValue{
			"userId":    &types.AttributeValueMemberS{Value: user.ID},
			"createdAt": &types.AttributeValueMemberS{Value: user.CreatedAt.Format(time.RFC3339Nano)},
			"updatedAt": &types.AttributeValueMemberS{Value: user.UpdatedAt.Format(time.RFC3339Nano)},
		},
	})
	var exists *types.ConditionalCheckFailedException
	if errors.As(err, &exists) {
		return nil
	}
	return err
}
