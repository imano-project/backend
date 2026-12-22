package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/imano-project/backend/internal/app/model"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// SaveCalendarState はコールバックで照合する state とユーザーIDを保存する。
func (r *AnonymousUsers) SaveCalendarState(ctx context.Context, state, userID string, expiresAt time.Time) error {
	_, err := r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.tokensTable),
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
		Item: map[string]types.AttributeValue{
			"PK":            &types.AttributeValueMemberS{Value: "CALENDAR_STATE#" + state},
			"SK":            &types.AttributeValueMemberS{Value: "USER"},
			userIDAttribute: &types.AttributeValueMemberS{Value: userID},
			"expiresAt":     &types.AttributeValueMemberN{Value: strconv.FormatInt(expiresAt.Unix(), 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("save calendar state: %w", err)
	}
	return nil
}

type Calendar struct {
	*AnonymousUsers
	accountsTable string
}

func NewCalendar(users *AnonymousUsers, table string) *Calendar {
	return &Calendar{AnonymousUsers: users, accountsTable: table}
}

// DeleteItem の条件判定と削除を一度に行い、同じ state の再利用を防ぐ。
func (r *Calendar) ConsumeCalendarState(ctx context.Context, state string) (string, error) {
	out, err := r.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: aws.String(r.tokensTable),
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "CALENDAR_STATE#" + state},
			"SK": &types.AttributeValueMemberS{Value: "USER"},
		},
		ConditionExpression:       aws.String("expiresAt > :now"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":now": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().Unix(), 10)}},
		ReturnValues:              types.ReturnValueAllOld,
	})
	var invalid *types.ConditionalCheckFailedException
	if errors.As(err, &invalid) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consume calendar state: %w", err)
	}
	id, ok := out.Attributes[userIDAttribute].(*types.AttributeValueMemberS)
	if !ok {
		return "", errors.New("missing calendar user")
	}
	return id.Value, nil
}

func (r *Calendar) SaveGoogleAccount(ctx context.Context, a model.UserGoogleAccount) error {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return err
	}
	_, err = r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        aws.String(r.accountsTable),
		Key:              map[string]types.AttributeValue{"userId": item["userId"], "googleSub": item["googleSub"]},
		UpdateExpression: aws.String("SET displayName = :name, refreshToken = :token, connectedAt = if_not_exists(connectedAt, :connected), updatedAt = :updated"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":name": item["displayName"], ":token": item["refreshToken"], ":connected": item["connectedAt"], ":updated": item["updatedAt"],
		},
	})
	return err
}
