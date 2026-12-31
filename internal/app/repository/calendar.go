package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/imano-project/backend/internal/app/model"
)

type Calendar struct {
	*AnonymousUsers
	accountsTable string
}

func NewCalendar(users *AnonymousUsers, table string) *Calendar {
	return &Calendar{AnonymousUsers: users, accountsTable: table}
}

// SaveCalendarState はコールバックで照合する state とユーザーIDを保存する。
func (r *Calendar) SaveCalendarState(ctx context.Context, state, userID, verifier string, expiresAt time.Time) error {
	_, err := r.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(r.tokensTable),
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
		Item: map[string]types.AttributeValue{
			"PK":            &types.AttributeValueMemberS{Value: "CALENDAR_STATE#" + state},
			"SK":            &types.AttributeValueMemberS{Value: "USER"},
			userIDAttribute: &types.AttributeValueMemberS{Value: userID},
			"codeVerifier":  &types.AttributeValueMemberS{Value: verifier},
			"expiresAt":     &types.AttributeValueMemberN{Value: strconv.FormatInt(expiresAt.Unix(), 10)},
		},
	})
	if err != nil {
		return fmt.Errorf("save calendar state: %w", err)
	}
	return nil
}

// DeleteItem の条件判定と削除を一度に行い、同じ state の再利用を防ぐ。
func (r *Calendar) ConsumeCalendarState(ctx context.Context, state, userID string) (string, error) {
	out, err := r.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: aws.String(r.tokensTable),
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "CALENDAR_STATE#" + state},
			"SK": &types.AttributeValueMemberS{Value: "USER"},
		},
		ConditionExpression:       aws.String("expiresAt > :now AND userId = :user AND attribute_exists(codeVerifier)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":user": &types.AttributeValueMemberS{Value: userID}, ":now": &types.AttributeValueMemberN{Value: strconv.FormatInt(time.Now().Unix(), 10)}},
		ReturnValues:              types.ReturnValueAllOld,
	})
	var invalid *types.ConditionalCheckFailedException
	if errors.As(err, &invalid) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consume calendar state: %w", err)
	}
	verifier, ok := out.Attributes["codeVerifier"].(*types.AttributeValueMemberS)
	if !ok {
		return "", errors.New("missing code verifier")
	}
	return verifier.Value, nil
}

func (r *Calendar) SaveGoogleAccount(ctx context.Context, a model.UserGoogleAccount) (time.Time, error) {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return time.Time{}, err
	}
	out, err := r.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        aws.String(r.accountsTable),
		Key:              map[string]types.AttributeValue{"userId": item["userId"], "googleSub": item["googleSub"]},
		ReturnValues:     types.ReturnValueUpdatedNew,
		UpdateExpression: aws.String("SET refreshToken = :token, connectedAt = if_not_exists(connectedAt, :connected), updatedAt = :updated"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":token": item["refreshToken"], ":connected": item["connectedAt"], ":updated": item["updatedAt"],
		},
	})
	if err != nil {
		return time.Time{}, err
	}
	var connected time.Time
	if err := attributevalue.Unmarshal(out.Attributes["connectedAt"], &connected); err != nil {
		return time.Time{}, err
	}
	if connected.IsZero() {
		return time.Time{}, errors.New("missing connectedAt")
	}
	return connected, nil
}
