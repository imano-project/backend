package model

import "time"

type UserGoogleAccount struct {
	UserID      string `dynamodbav:"userId"`      // ユーザーID
	GoogleSub   string `dynamodbav:"googleSub"`   // GoogleアカウントID
	DisplayName string `dynamodbav:"displayName"` // 表示名
	// AES-256-GCM で暗号化した値（先頭に nonce を含む）。
	RefreshToken []byte    `dynamodbav:"refreshToken"` // リフレッシュトークン
	ConnectedAt  time.Time `dynamodbav:"connectedAt"`  // 連携日時
	UpdatedAt    time.Time `dynamodbav:"updatedAt"`    // 更新日時
}
