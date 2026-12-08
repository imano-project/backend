package model

import "time"

type User struct {
	ID        string     `dynamodbav:"userId"`              // ユーザーID
	AppAttest *AppAttest `dynamodbav:"appAttest,omitempty"` // App Attest情報
	CreatedAt time.Time  `dynamodbav:"createdAt"`           // 登録日時
	UpdatedAt time.Time  `dynamodbav:"updatedAt"`           // 更新日時
}

type AppAttest struct {
	KeyID     string    `dynamodbav:"keyId"`     // 鍵ID
	PublicKey []byte    `dynamodbav:"publicKey"` // 公開鍵
	Counter   uint32    `dynamodbav:"counter"`   // 署名カウンター
	CreatedAt time.Time `dynamodbav:"createdAt"` // 鍵登録日時
}
