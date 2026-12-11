package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

var ErrInvalidInstallationToken = errors.New("invalid installation token")

type AnonymousUsers interface {
	GetOrCreate(ctx context.Context, installationHash string, generateUserID func() string) (string, error)
}

type Registration struct {
	users AnonymousUsers
}

// NewRegistration はユーザーの保存先を受け取り、匿名登録サービスを作る。
func NewRegistration(users AnonymousUsers) *Registration {
	return &Registration{users: users}
}

// Register は端末トークンを検証してハッシュ化し、対応する匿名ユーザーの取得または作成を依頼する。
func (s *Registration) Register(ctx context.Context, installationToken string) (string, error) {
	// TODO(App Attest): 本番の匿名登録では、検証済みの鍵情報を登録処理に渡す。
	if len(installationToken) != 64 {
		return "", ErrInvalidInstallationToken
	}
	token, err := hex.DecodeString(installationToken)
	if err != nil {
		return "", ErrInvalidInstallationToken
	}
	hash := sha256.Sum256(token)
	return s.users.GetOrCreate(ctx, hex.EncodeToString(hash[:]), rand.Text)
}
