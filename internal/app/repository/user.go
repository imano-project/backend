package repository

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/imano-project/backend/internal/app/model"
)

const userIDAttribute = "userId"

type AnonymousUsers struct {
	db          *dynamodb.Client
	tokensTable string
	usersTable  string
}

// NewAnonymousUsers は DynamoDB クライアントとテーブル名を受け取り、匿名ユーザー用のリポジトリを作る。
func NewAnonymousUsers(db *dynamodb.Client, tokensTable, usersTable string) *AnonymousUsers {
	return &AnonymousUsers{db: db, tokensTable: tokensTable, usersTable: usersTable}
}

// Create stores the user and token hash atomically.
func (r *AnonymousUsers) Create(ctx context.Context, user model.User, tokenHash string) error {
	token := map[string]types.AttributeValue{
		"PK":            &types.AttributeValueMemberS{Value: "AUTH_TOKEN#" + tokenHash},
		"SK":            &types.AttributeValueMemberS{Value: "USER"},
		userIDAttribute: &types.AttributeValueMemberS{Value: user.ID},
	}
	item, err := attributevalue.MarshalMap(user)
	if err != nil {
		return fmt.Errorf("marshal anonymous user: %w", err)
	}
	_, err = r.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{Put: &types.Put{
				TableName:           aws.String(r.tokensTable),
				Item:                token,
				ConditionExpression: aws.String("attribute_not_exists(PK)"),
			}},
			{Put: &types.Put{
				TableName:           aws.String(r.usersTable),
				Item:                item,
				ConditionExpression: aws.String("attribute_not_exists(" + userIDAttribute + ")"),
			}},
		},
	})
	if err != nil {
		return fmt.Errorf("create anonymous user transaction: %w", err)
	}
	return nil
}

// UserIDByTokenHash は未登録のトークンの場合、空のユーザーIDを返す。
func (r *AnonymousUsers) UserIDByTokenHash(ctx context.Context, hash string) (string, error) {
	result, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.tokensTable), ConsistentRead: aws.Bool(true),
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "AUTH_TOKEN#" + hash},
			"SK": &types.AttributeValueMemberS{Value: "USER"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("get anonymous token: %w", err)
	}
	if result.Item == nil {
		return "", nil
	}
	id, ok := result.Item[userIDAttribute].(*types.AttributeValueMemberS)
	if !ok || id.Value == "" {
		return "", fmt.Errorf("missing user ID on anonymous token")
	}
	return id.Value, nil
}
