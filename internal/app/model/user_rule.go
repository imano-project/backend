package model

import "time"

type UserRule struct {
	UserID    string        `dynamodbav:"userId"`    // ユーザーID
	RuleID    string        `dynamodbav:"ruleId"`    // ルールID
	Name      string        `dynamodbav:"name"`      // ルール名称
	Content   string        `dynamodbav:"content"`   // ルール内容
	Type      string        `dynamodbav:"type"`      // ルール種別
	Enabled   bool          `dynamodbav:"enabled"`   // 有効状態
	Condition RuleCondition `dynamodbav:"condition"` // 適用条件
	Minutes   int           `dynamodbav:"minutes"`   // 時間指定（分）
	CreatedAt time.Time     `dynamodbav:"createdAt"` // 登録日時
	UpdatedAt time.Time     `dynamodbav:"updatedAt"` // 更新日時
}

type RuleCondition struct {
	Type     string   `dynamodbav:"type"`               // 条件種別（place / keyword）
	PlaceID  string   `dynamodbav:"placeId,omitempty"`  // 場所ID（場所条件の場合のみ）
	Keywords []string `dynamodbav:"keywords,omitempty"` // キーワード（キーワード条件の場合のみ）
}
