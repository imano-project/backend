package repository

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/imano-project/backend/internal/app/model"
)

type googleOwner struct {
	PK          string    `dynamodbav:"PK"`
	SK          string    `dynamodbav:"SK"`
	UserID      string    `dynamodbav:"userId"`
	Revision    string    `dynamodbav:"revision"`
	ConnectedAt time.Time `dynamodbav:"connectedAt"`
}

func googleOwnerKey(sub string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{
		"PK": &types.AttributeValueMemberS{Value: "GOOGLE_SUB#" + sub},
		"SK": &types.AttributeValueMemberS{Value: "OWNER"},
	}
}

// SaveGoogleAccount は Google の sub ごとに所有者を一人に限定する。
// 読み取り後に他の連携が完了した場合、古い情報に基づく削除・上書きは行わない。
func (r *Calendar) SaveGoogleAccount(ctx context.Context, a model.UserGoogleAccount) (time.Time, error) {
	if a.UserID == "" || a.GoogleSub == "" || len(a.RefreshToken) == 0 || a.ConnectedAt.IsZero() {
		return time.Time{}, errors.New("incomplete Google account")
	}
	out, err := r.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(r.tokensTable), Key: googleOwnerKey(a.GoogleSub), ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("read Google owner: %w", err)
	}
	claim := &types.Put{TableName: aws.String(r.tokensTable)}
	var previousUserID string
	if len(out.Item) == 0 {
		claim.ConditionExpression = aws.String("attribute_not_exists(PK)")
	} else {
		var old googleOwner
		if err := attributevalue.UnmarshalMap(out.Item, &old); err != nil {
			return time.Time{}, err
		}
		if old.UserID == "" || old.Revision == "" || old.ConnectedAt.IsZero() {
			return time.Time{}, errors.New("invalid Google owner")
		}
		claim.ConditionExpression = aws.String("revision = :revision")
		claim.ExpressionAttributeValues = map[string]types.AttributeValue{":revision": &types.AttributeValueMemberS{Value: old.Revision}}
		if old.UserID == a.UserID {
			a.ConnectedAt = old.ConnectedAt
		} else {
			previousUserID = old.UserID
		}
	}
	claim.Item, err = attributevalue.MarshalMap(googleOwner{
		PK: "GOOGLE_SUB#" + a.GoogleSub, SK: "OWNER", UserID: a.UserID, Revision: rand.Text(), ConnectedAt: a.ConnectedAt,
	})
	if err != nil {
		return time.Time{}, err
	}
	account, err := attributevalue.MarshalMap(a)
	if err != nil {
		return time.Time{}, err
	}
	table := aws.String(r.accountsTable)
	writes := []types.TransactWriteItem{
		{Put: claim},
		{Put: &types.Put{TableName: table, Item: account}},
	}
	if previousUserID != "" {
		writes = append(writes, types.TransactWriteItem{Delete: &types.Delete{
			TableName: table, Key: map[string]types.AttributeValue{
				userIDAttribute: &types.AttributeValueMemberS{Value: previousUserID},
				"googleSub":     account["googleSub"],
			},
		}})
	}
	_, err = r.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: writes})
	if err != nil {
		return time.Time{}, fmt.Errorf("transfer Google account: %w", err)
	}
	return a.ConnectedAt, nil
}
