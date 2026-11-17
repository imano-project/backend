# IMANO backend

Goの単一モジュールで構成するモジュラーモノリスです。今回は実行環境のみを用意し、業務API・分析・予測・認証は未実装です。

## システム構成

本プロジェクトでは、GoとEchoを使用したモジュラーモノリスアーキテクチャを採用します。

現在はローカル環境での初期開発を進めており、将来的にAWSへのデプロイを想定しています。

### 本番環境（想定）

| サービス | 用途 |
| --- | --- |
| Amazon API Gateway（HTTP API） | APIリクエストの受付 |
| AWS Lambda | バックエンド処理の実行 |
| Amazon ECR | Lambda用コンテナイメージの管理 |
| Amazon DynamoDB | ユーザー情報・設定情報の保存 |
| Amazon S3 | 行動履歴・分析結果・予測結果の保存 |
| Amazon EventBridge | 行動分析・予測処理の定期実行 |
| Amazon SQS | 非同期処理のためのメッセージキュー |
| Amazon Cognito | 認証・アクセス制御 |
| AWS IAM | AWSリソースへのアクセス権限管理 |
| Amazon CloudWatch | ログの収集・監視 |

AWS Lambdaは以下の3系統で構成します。

- `history`：行動履歴の保存、分析・予測結果の取得、空き時間の提案
- `analyzer`：行動履歴の分析、行動予測の生成
- `app`：ユーザー・場所・マイルール・カレンダー連携の管理

API GatewayのHTTP APIは本番環境の設計方針です。現在のHTTP LambdaはREST APIのpayload v1に対応しており、HTTP APIのpayload v2への対応は今後行います。

### 開発環境（現在の構成）

| 技術・サービス | 用途 |
| --- | --- |
| Go + Echo | HTTP APIの実行 |
| Docker Compose | ローカルコンテナの管理 |
| DynamoDB Local | ユーザー情報・設定情報の保存 |
| MinIO | 行動履歴・分析結果・予測結果の保存 |
| AWS SDK for Go v2 | DynamoDB・S3互換ストレージへのアクセス |

開発環境では、DynamoDB LocalとMinIOを使用してAWSのデータ保存機能をローカルで再現します。

現在は最小構成での初期構築段階であり、APIや行動分析・予測機能は段階的に実装します。

本番環境の構成は現時点の設計方針であり、開発状況に応じて変更する可能性があります。

## 構成

- `cmd/history`：履歴系HTTP Lambdaの起動処理
- `cmd/app`：ユーザー・場所・マイルール・カレンダー連携系HTTP Lambdaの起動処理
- `cmd/analyzer`：分析・予測系イベントLambdaの起動処理
- `internal/history`、`internal/app`：`handler` / `service` / `repository` / `model`
- `internal/analysis`：`service` / `repository` / `model`
- `internal/platform`：`aws` / `auth` / `config` / `httpserver`（共通HTTP起動処理）
- `cmd/local-init`：開発用テーブル・バケットの初期化。Lambdaへのデプロイ対象外

未実装の層は`.gitkeep`でディレクトリだけを保持しています。`cmd`に業務ロジックは置きません。HTTPはEcho v4を使用し、現時点では稼働確認用の`GET /healthz`のみです。その他のURLは404を返します。analyzerはローカルでは待機し、Lambdaイベント受信時には未実装エラーを返します。

## ローカルでの起動

Docker Engine / Docker DesktopとDocker Compose v2が必要です。以下はすべてリポジトリルートで実行します。

```sh
cp .env.example .env
docker compose --env-file .env -f docker/compose.yaml up -d --build
docker compose --env-file .env -f docker/compose.yaml ps -a
docker compose --env-file .env -f docker/compose.yaml logs local-init
curl -f http://localhost:8080/healthz
curl -f http://localhost:8081/healthz
```

`local-init`の終了コードが0なら初期化完了です。DynamoDB Local・MinIOが応答するまで最大2分間リトライし、初期化成功後にapp・history・analyzerを起動します。失敗した場合はログを確認して`up -d`を再実行してください。

| 接続先 | URL |
| --- | --- |
| app | http://localhost:8080 |
| history | http://localhost:8081 |
| DynamoDB Local | http://localhost:8000 |
| MinIO S3 | http://localhost:9000 |
| MinIO Console | http://localhost:9001 |

MinIOは配布イメージの取得に依存しないよう、[公式ソースの固定リリース](https://github.com/minio/minio/releases/tag/RELEASE.2025-10-15T17-29-55Z)を`docker/minio.Dockerfile`でビルドします。初回は依存関係の取得とコンパイルに時間がかかります。このバージョンのConsoleはオブジェクト操作用で、管理機能は限定されています。

MinIO Consoleには`.env`の`AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY`でログインできます。サンプル認証情報はローカル専用です。公開ポートは127.0.0.1に限定し、変更する場合は`.env`の各`*_PORT`を設定します。

### 初期化と永続化

DynamoDBの`imano-history`・`imano-analysis`・`imano-app`と、MinIOの`imano-local`バケットを作成します。名前は`.env`から変更できます。テーブルは共通で文字列の`PK`（パーティションキー）と`SK`（ソートキー）を使用します。これは環境確認用の暫定スキーマで、業務上のアクセスパターン・インデックスは未設計です。

既存リソースは削除せず再利用します。既存テーブルのスキーマ変更やマイグレーションは行いません。初期化のみ再実行する場合：

```sh
docker compose --env-file .env -f docker/compose.yaml run --rm local-init
```

データは`dynamodb-data`・`minio-data`の名前付きDocker Volumeに保存します。DynamoDB Localはボリュームへの書き込み権限を確保するためコンテナ内rootで実行します。

### ログ・停止・再開

```sh
docker compose --env-file .env -f docker/compose.yaml logs -f app history analyzer
docker compose --env-file .env -f docker/compose.yaml stop
docker compose --env-file .env -f docker/compose.yaml up -d
```

コンテナとネットワークも削除する場合（データは保持）：

```sh
docker compose --env-file .env -f docker/compose.yaml down
```

データも破棄して初期化し直す場合のみ：

```sh
docker compose --env-file .env -f docker/compose.yaml down -v
docker compose --env-file .env -f docker/compose.yaml up -d --build
```

コード変更時は`up -d --build`で再ビルドします。ホットリロードは導入していません。

## AWS接続とLambdaイメージ

`internal/platform/aws.New`がAWS SDK for Go v2のDynamoDB / S3クライアントを生成します。ローカルでは`DYNAMODB_ENDPOINT`と`S3_ENDPOINT`を指定し、MinIOにはpath-styleで接続します。`.env`はComposeが読み込み、Goプロセス自体は.envファイルを読みません。

本番では両エンドポイントを設定せず、`AWS_REGION`とLambda実行ロールを利用します。ローカル用アクセスキーを本番に渡さないでください。AWS上のテーブル・バケット・IAM・API Gateway・イベントソースの構築とデプロイ自動化は今回の範囲外です。`local-init`は本番で実行しません。

3つの実行単位を同じDockerfileから個別イメージとしてビルドします。

```sh
docker build --platform linux/arm64 --build-arg SERVICE=history -t imano-history .
docker build --platform linux/arm64 --build-arg SERVICE=analyzer -t imano-analyzer .
docker build --platform linux/arm64 --build-arg SERVICE=app -t imano-app .
```

Lambda側もarm64に設定します。x86_64を使用する場合は`--platform linux/amd64`に変更します。実行ベースは`provided:al2023`です。HTTP LambdaはAPI Gateway REST APIのpayload v1イベントを受け取ります。HTTP APIのpayload v2には未対応です。ローカルでは同じバイナリが直接HTTPを提供します。

参考：[AWSのGoコンテナ手順](https://docs.aws.amazon.com/lambda/latest/dg/go-image.html)、[Echo Lambdaアダプター](https://github.com/awslabs/aws-lambda-go-api-proxy/tree/master/echo)。

## Goでの確認

Go 1.25.5以上で実行できます。依存関係は`go.mod`と`go.sum`で固定しています。

```sh
go test ./...
go vet ./...
```

ホストからAWS SDKでローカルサービスへ接続する場合、環境変数に認証情報・リージョンを設定し、`DYNAMODB_ENDPOINT=http://localhost:8000`と`S3_ENDPOINT=http://localhost:9000`を指定します。Compose内の`dynamodb`・`minio`というホスト名はホストOSからは利用できません。
