package model

import "time"

type UserGoogleAccount struct {
	UserID      string `dynamodbav:"userId"`      // ユーザーID
	GoogleSub   string `dynamodbav:"googleSub"`   // GoogleアカウントID
	DisplayName string `dynamodbav:"displayName"` // 表示名
	// TODO: 保存時に暗号化し、Google APIの呼び出しに使うときに復号する。
	RefreshToken []byte    `dynamodbav:"refreshToken"` // リフレッシュトークン
	ConnectedAt  time.Time `dynamodbav:"connectedAt"`  // 連携日時
	UpdatedAt    time.Time `dynamodbav:"updatedAt"`    // 更新日時
}
