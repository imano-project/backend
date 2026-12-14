# IMANO backend

Go + Echo のバックエンドです。ローカルでは DynamoDB Local と MinIO を使います。現在、HTTP API は稼働確認用の `/healthz` を提供しています。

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
