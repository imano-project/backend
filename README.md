# IMANO backend

Go + Echo のバックエンドです。ローカルでは DynamoDB Local と MinIO を使います。

[AWS構成・設計履歴](AWS_ARCHITECTURE.md)

## 使用バージョン

| 技術 | バージョン |
| --- | --- |
| Go | 1.25.5（ローカルは 1.25.5 以上） |
| Echo | 4.13.4 |
| Docker Compose | v2 |
| DynamoDB Local | 2.6.1 |
| MinIO | `RELEASE.2025-10-15T17-29-55Z` |

## ローカル起動

Make と Docker Compose v2 が必要です。リポジトリルートで実行します。

```sh
make up
```

`make up` は初回に `.env.example` から `.env` を作成します。起動後は `make health` で疎通を確認できます。初期化の状況は `make ps`、失敗時のログは `make init-logs` で確認できます。

| 接続先 | デフォルト |
| --- | --- |
| app | http://localhost:8080 |
| history | http://localhost:8081 |
| DynamoDB Local | http://localhost:8000 |
| MinIO S3 | http://localhost:9000 |
| MinIO Console | http://localhost:9001 |

MinIO Console のログインには `.env` の `AWS_ACCESS_KEY_ID` と `AWS_SECRET_ACCESS_KEY` を使います。`.env.example` の認証情報はローカル開発専用です。

## 開発

- `make up` でコード変更を反映します。
- `make stop` で停止し、`make start` で再開します。
- `make test vet` で Go のテストと静的チェックを実行します。
- `make lambda-build` で Lambda イメージをビルドします（デフォルトは arm64）。

全コマンドは `make help` で確認できます。`make down-volumes` はローカルデータも削除します。

### Googleカレンダー連携（ローカル開発）

Google Cloud のウェブアプリ用 OAuth クライアントで、承認済みリダイレクト URI に `http://localhost:8080/app/calendar/callback` を登録します。
次の値を `.env` に設定して app コンテナを再作成してください。

- `GOOGLE_CLIENT_ID` と `GOOGLE_CLIENT_SECRET` は同じクライアントの値を使います。
- `GOOGLE_REDIRECT_URI` は上記の登録値と完全に一致させます。
- `GOOGLE_TOKEN_KEY` は `openssl rand -base64 32` で一度生成します。変更すると保存済みのリフレッシュトークンを復号できなくなります。

1. `POST /app/auth/register` で取得したトークンを `Authorization: Bearer <token>` に設定して `GET /app/calendar/auth-url` を呼び出します。
2. レスポンスの Cookie を保持した同じブラウザで `authUrl` に遷移します。ローカルではホスト名を `localhost` に統一し、プロキシ経由なら `Set-Cookie` も転送します。
3. Google が `GET /app/calendar/callback` に戻ると、ブラウザの Cookie と有効期限10分の使い捨て state を照合します。要求する権限は `openid` と `calendar.events`（予定の取得・追加・変更・削除）です。両方の許可を確認し、ユーザーIDと Google の sub をキーに暗号化済みリフレッシュトークンを保存します。完了画面はブラウザに表示されます。

ローカルでは `local-init` が `APP_TABLE` の `expiresAt` に TTL を設定します。削除は非同期です。期限切れの判定は TTL の有無にかかわらず実行します。
