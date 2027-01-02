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

Google Cloud のウェブアプリ用 OAuth クライアントに、アプリが受け取れる HTTPS の戻り先を登録します。Google はこの URL に GET で戻ります。`POST /app/calendar/callback` はその後にアプリが呼ぶ API です。

- `GOOGLE_CLIENT_ID` と `GOOGLE_CLIENT_SECRET` は同じクライアントの値を使います。
- `GOOGLE_REDIRECT_URI` は登録値と完全に一致させます。ローカルではクライアント側に戻り先を用意してください。
- `GOOGLE_TOKEN_KEY` は `openssl rand -base64 32` で一度生成します。変更すると保存済みのリフレッシュトークンを復号できなくなります。

1. アプリが匿名登録で得た Bearer トークンで `GET /app/calendar/auth-url` を呼び、返された `authUrl` の state を認証ごとに保持します。
2. iOS では `ASWebAuthenticationSession` で `authUrl` を開き、アプリに関連付けた HTTPS のホストとパスで認証結果を受け取ります。キャンセルや拒否の場合は処理を中止します。
3. 戻り先と state が開始時の値に一致することを確認し、同じユーザーの Bearer トークンで次のリクエストを送ります。Cookie は不要です。

```http
POST /app/calendar/callback
Authorization: Bearer <token>
Content-Type: application/json

{"code":"<Googleの認可コード>","state":"<開始時のstate>"}
```

バックエンドは所有者と有効期限（10分）を確認して state を一度だけ消費し、保存していた PKCE verifier でコードを交換します。権限は `openid` と `calendar.events` です。Google の sub とユーザーIDに紐付けて暗号化したリフレッシュトークンを保存します。成功時は `connected`（true）と `connectedAt`（初回連携日時）を JSON で返します。Googleアカウントのメールアドレスは要求・保存・返却しません。

ローカルでは `local-init` が `APP_TABLE` の `expiresAt` に TTL を設定します。削除は非同期です。期限切れの判定は TTL の有無にかかわらず実行します。

### Googleアカウントの再連携

1人のIMANOユーザーに複数のGoogleアカウントを連携できます。同じGoogleアカウント（`sub`）の連携先は常に1人です。

- 同じユーザーが再認証すると、初回の連携日時を維持してトークンを更新します。
- 再インストールや別端末で異なるユーザーIDから再連携すると、認証成功後に旧連携の行を削除し、新しいユーザーの連携を保存します。他のGoogleアカウントや過去のIMANOデータは移行しません。
- `APP_TABLE` の `PK=GOOGLE_SUB#<sub>`、`SK=OWNER` に所有者と更新ごとの識別子を記録します。所有者の条件付き更新と連携行の削除・保存は同じトランザクションで行います。競合で失敗した場合は認証からやり直してください。
- 所有者の記録がない場合は、旧形式の重複を検出するため連携テーブルをスキャンします。既存の重複は該当するGoogleアカウントの再連携時に解消されます。旧トークンの削除はDynamoDB内で行い、Google側のアクセス許可は取り消しません。
