# IMANO AWS構成と設計履歴

現行の構成図は、共有された行動予測システムの構成に基づく。初期の設計と構成変更の履歴はリポジトリの記録を参照する。 [本番設計を記載したREADME](https://github.com/imano-project/backend/blob/1a0c48a/README.md)

## システム概要

IMANOは、ユーザーの次の行動をサポートするiPhoneアプリです。位置情報から行動履歴を作成し、その履歴、Googleカレンダーに登録された予定、ユーザーが登録したルールなどをもとに、次の行動を予測します。予測に基づいて、そのときユーザーに必要な情報をアプリに表示します。

## 現行のAWS構成図　v3

```mermaid
flowchart TB
    C["クライアント"]

    subgraph AWS["AWS"]
        subgraph ENTRY["認証・API"]
            U["Amazon Cognito"]
            G["Amazon API Gateway"]
        end

        subgraph BATCH["定期実行"]
            T["EventBridge Scheduler"]
            Q["Amazon SQS"]

            T --> Q
        end

        subgraph COMPUTE["処理層"]
            H["Lambda app"]
            P["Lambda history"]
            N["Lambda analyzer"]
        end

        subgraph STORAGE["データストレージ"]
            S[("Amazon DynamoDB")]
            D[("Amazon S3")]
        end

        U -.->|認証連携| G
        G --> H
        G --> P
        Q --> N

        H --> S
        P --> S
        P --> D
        N --> D
    end

    C -->|認証| U
    C -->|APIアクセス| G
```

クライアントはCognitoで認証し、API Gatewayにアクセスする。DynamoDBには `app` と `history` が接続する。位置情報と行動予測の結果には同じS3を使う。
処理層からデータストレージへの矢印は、データの保存経路を示す。取得のみを行う接続については、視認性を考慮して省略している。

## 構成を決める際の前提と要件

- **一人で運用・保守できること。** 運用担当は一人のため、日常の設定変更や監視、障害対応にかかる工数を抑える。
- **小規模運用時の費用を抑えられること。** 自己負担での運用も想定し、利用が少ない段階の固定費をできるだけ抑える。
- **小規模に始め、利用者の増加に対応できること。** 対象ユーザーが限られるため、初期は小規模な利用を想定する。利用者が増えた場合も、大きな構成変更をせずに処理能力を拡張できるようにする。

## 利用サービス一覧

現行の構成と前述の要件に照らして、各サービスの採用理由を整理する。

| サービス名 | 採用理由 |
| --- | --- |
| Amazon API Gateway | APIの入口を一か所にまとめ、Cognitoと連携しながらリクエストを各Lambdaに振り分けるため。 |
| AWS Lambda | オンデマンド実行では呼び出し回数と実行時間に応じた課金となり、常時稼働するEC2の費用を抑えられるため。 |
| Amazon ECR | Lambda用コンテナイメージをAWS内で保管し、各関数のデプロイに使うイメージを管理するため。 |
| Amazon DynamoDB | オンデマンドモードではRDSのようなDBインスタンスの常時稼働料金が不要であり、リクエスト量と保存データ容量に応じた従量課金によって、小規模な運用時のコストを抑えられるため。 |
| Amazon S3 | 大量の行動履歴や行動予測結果を低コストで蓄積・管理するのに適しているため。 |
| Amazon EventBridge Scheduler | 行動予測の実行イベントを決まった間隔でSQSに送るため。 |
| Amazon SQS | 複数ユーザーの行動予測処理が集中した際の負荷を平準化し、処理要求の保持および処理失敗時の再試行を可能にするため。 |
| Amazon Cognito | ログインとトークン発行をAWSに任せ、認証基盤の実装・運用負荷を抑えるため。 |
| AWS IAM | Lambdaごとに必要な権限を実行ロールで付与し、固定のAWSアクセスキーの管理を省くため。 |
| Amazon CloudWatch | ログとメトリクスを一か所で確認し、エラーの検知や原因の調査をしやすくするため。 |

[AWS Lambdaの料金](https://aws.amazon.com/lambda/pricing/) · [Amazon DynamoDBの料金](https://aws.amazon.com/dynamodb/pricing/)

[サービス一覧の出典](https://github.com/imano-project/backend/blob/1a0c48a/README.md)

## 小規模運用時の月額コスト試算

初期運用はユーザー100人を想定する。料金は ap-southeast-2（シドニー）リージョンの単価で計算し、AWS無料枠を適用した後の月額を記載する。

**試算の前提条件**

| 条件 | 値 |
| --- | --- |
| ユーザー数 | 100人 |
| APIリクエスト数 | 20回/人/日 |
| Lambda（app・history）実行時間 | 200ms・256MB |
| Lambda（analyzer）実行時間 | 5秒/人・512MB、全体で1日1回 |
| DynamoDB読み取り | 360回/人/月 |
| DynamoDB書き込み | 120回/人/月 |
| S3保存量 | 3MB/人/月（新規追加分） |
| Cognito MAU | 100人（全ユーザー） |
| API種別 | REST API |

**月額試算**

| サービス名 | 月間利用量 | 月額概算（USD） |
| --- | --- | ---: |
| Amazon API Gateway | 60,000リクエスト（20回 × 100人 × 30日）、単価 $3.50/100万 | $0.21 |
| AWS Lambda（app・history） | 60,000回・3,000 GB秒、無料枠（40万GB秒・100万回）内 | $0.00 |
| AWS Lambda（analyzer） | 30回・7,500 GB秒、API系と合算10,500 GB秒で無料枠内 | $0.00 |
| Amazon DynamoDB | 36,000 RRU・12,000 WRU、100万未満のため $0.01未満 | $0.01未満 |
| Amazon S3 | 300MB/月（累積、1年後で約3.6GB）、単価 $0.025/GB | $0.01〜$0.10 |
| Amazon EventBridge Scheduler | 30回/月（1日1回 × 30日）、無料枠（1,400万回）内 | $0.00 |
| Amazon SQS | 3,000メッセージ/月、無料枠（100万）内 | $0.00 |
| Amazon Cognito | 100 MAU、無料枠（10,000 MAU）内 | $0.00 |
| AWS IAM | 標準のロールとポリシーのみ使用 | $0.00 |
| Amazon CloudWatch | ログ約60MB/月、無料枠（5GB）内 | $0.00 |
| Amazon ECR | 3イメージで1GB未満、単価 $0.11/GB | $0.05〜$0.11 |
| **合計** | | **約 $0.30〜$0.45** |

現時点ではLambdaの無料枠（月40万GB秒・100万回）に余裕があるため、Lambda費用はほぼ発生しない。ユーザー数が3,000〜5,000人を超えると無料枠を超え始め、コスト構造が変わる。S3はデータが累積するため、運用期間が長くなるにつれて保存コストが増加する。

[AWS Pricing Calculator](https://calculator.aws/) · [AWS IAMの料金情報](https://docs.aws.amazon.com/IAM/latest/UserGuide/introduction.html#service-cost) · [Amazon ECRの料金](https://aws.amazon.com/ecr/pricing/)

## 企業説明（構成に関するフィードバックだけ抜粋）

### 2026年10月20日

**Q. Googleカレンダーを利用するのであれば、Googleアカウントによるログインも容易に実装できるのではないか。**

A. Googleアカウントによるログインを採用しない理由の一つとして、ユーザーにログインを意識せずアプリを利用してもらいたいという考えがあります。カレンダー連携や住所登録などの初期設定はスキップ可能ではあるものの、ユーザーの負担を軽減するため、これ以上登録や認証の手順を増やしたくないと考えています。そのため、アプリの認証とGoogleカレンダー連携を分離する方針としています。

**フィードバック**

> コスト監視できると、いいですね。それによってコスト削減だったりに繋がる可能性があるので

## 中間発表

### 2026年11月24日

**Q. なぜEC2やECSではなくLambdaなのか？**

A. 常にサーバーを起動しておく必要がなく、APIリクエストや定期実行など、必要なタイミングで処理を実行できるためです。サーバーの管理負担やコストを抑えられると考えました。

**フィードバック**

> AWSのサーバーレスアプリケーションを採用してコストを意識したマネタイズも申し分なく、構成図を使用した可視化も視認性が高く素晴らしかったです
> 「行動予測機能」の処理？だったかと思いますが、SQSを採用されていたかと思います。処理の内容を理解しているわけではないので、あくまで参考までですが、もし処理内容(エラーハンドリングなど)が複雑だったりするのであればStepFunctionsの採用もありかと思います。（コスト重視で行くなら断然SQSですが...）

### 先生方からのフィードバック

**Q. 常時起動型のEC2やECSと違い、Lambdaの場合パフォーマンスの低下がみられるがどう考えているか。**

A. このアプリでは、ユーザーの操作に対して即時の応答が求められる処理は少ないため、利用への影響は小さいと考えています。

## 現在に至るまでの構成図

### 9/29 v1 初期開発環境

```mermaid
flowchart TB
    C["クライアント"]

    subgraph AWS["AWS"]
        subgraph ENTRY["API"]
            G["Amazon API Gateway"]
        end

        subgraph BATCH["定期実行"]
            T["EventBridge Scheduler"]
            A["Amazon Athena"]

            T --> A
        end

        subgraph COMPUTE["処理層"]
            H["Lambda app"]
            P["Lambda history"]
            N["Lambda analyzer"]
        end

        subgraph STORAGE["データストレージ"]
            S[("Amazon DynamoDB")]
            D[("Amazon S3")]
        end

        G --> H
        G --> P
        A --> N

        H --> S
        P --> S
        P --> D
        N --> D
    end

    C -->|APIアクセス| G
```

**Amazon Athenaを採用しなかった理由**

位置情報はセンシティブなデータのため、保存期間を必要な範囲に限る方針とした。この方針では、Athenaを使って分析するほどのデータ量を見込まないため、現行構成ではAthenaを採用しない。

### 10/1~ v2? 
バックエンドの実行基盤としてAmazon ECS、データベースとしてAmazon RDSを検討した。想定する処理量と小規模運用時の費用を踏まえ、最終的に現在の構成、AWS LambdaとAmazon DynamoDBを採用した。

Amazon ECS
行動履歴の定期処理が、当初想定していたLambdaの実行上限（15分）を超える可能性があったため、ECSを候補に挙げた。その後、Lambdaの実行上限が30分に延長されたことで、想定する処理量であれば上限内に収まる見込みだとチームで判断し、Lambdaを採用した。 [AWS Lambdaのタイムアウト設定](https://docs.aws.amazon.com/lambda/latest/dg/configuration-timeout.html)

Amazon RDS
RDSのオンデマンドDBインスタンスを常時稼働させると、リクエストが少ない期間もインスタンスの稼働時間と確保したストレージ容量に応じた費用がかかる。「小規模運用時の費用を抑えられること」という構成要件を踏まえ、読み書きの量と保存データ容量に応じて課金されるオンデマンドモードのDynamoDBを採用した。 [Amazon RDSの課金](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_OnDemandDBInstances.html) · [Amazon DynamoDBの料金](https://aws.amazon.com/dynamodb/pricing/)


