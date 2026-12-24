# mise & しなものノート

小さなお店の店主が、**スマホで商品の在庫を記録し、発注忘れと売り切れを防ぐ**ための在庫・商品管理アプリです。AWS（Lightsail・Cognito）に載せて、実際に動かしています。

- **だれの困りごとか**：在庫を紙やノート・表計算で管理している小さなお店（スタッフ 1〜5 人）。数え忘れ・記録漏れで、売り切れと発注忘れが起きる。月末に棚卸しをしても、帳簿と実物が合わない理由が分からない。
- **どう解くか**：入荷・出荷をスマホで記録し、「残り少ない」「発注済みか」をひと目で見せる。棚卸しのズレは、AI が原因の候補を出す。
- 企画の詳細：[docs/planning.md](docs/planning.md)／要件：[docs/requirements.md](docs/requirements.md)

> 作った人：お店のレジ・接客と、ヘルプデスクの経験があります。AWS ソリューションアーキテクト アソシエイト（SAA）を持っています。現場の困りごとから作り、AWS での公開と運用まで一人で行いました。

## 画面

スマホで使う想定の画面です（開発用の確認データ。写真は docs/report-images）。

| 商品一覧 | 入出荷の記録 |
| --- | --- |
| ![商品一覧](docs/report-images/02-products.png) | ![入出荷の記録](docs/report-images/03-move.png) |

| 棚卸し＋AI のズレの原因の候補 | 売上・粗利 |
| --- | --- |
| ![棚卸しと AI](docs/report-images/06-stocktake-ai.png) | ![売上・粗利](docs/report-images/07-sales.png) |

※ 棚卸しの写真の AI の答えは、確認用の「にせもの」です（本物の AI は呼んでいません）。

## 主な機能

- **商品一覧**：在庫・発注点・在庫の金額。残り少ない商品は「未発注」「入荷待ち」に分けて上に出す。在庫 0 は別の色で「在庫なし」。
- **入荷・出荷・破損の記録**：1 件ずつ、またはまとめて。在庫がマイナスになる記録は保存しない。
- **記録を消さない訂正**：間違えた記録は直さず、「取り消す記録」と「正しい記録」を足す。あとから理由を追える。
- **発注済みの印・発注書**：発注した商品に印を付け、入荷を記録すると自動で外れる。
- **売上・粗利**（月ごと）、**CSV の書き出し**。
- **棚卸し**：数えた数との差（ズレ）とロスの金額を残す。ズレの原因は、**AI（Claude）が候補と確かめることを出す**（候補だけで、在庫は変えない。回数と料金に上限あり）。
- **毎朝のメール通知**：残り少ない商品を、仕入れ先ごとにまとめて送る。
- **ログイン**：AWS Cognito。お店ごとにデータを分け、自分のお店のデータだけ見られる。

画面の一覧：[docs/screens.md](docs/screens.md)／業務ルール：[docs/business-rules.md](docs/business-rules.md)／API：[docs/openapi.yaml](docs/openapi.yaml)

## 技術スタック

| 分類 | 技術 |
| --- | --- |
| 画面 | React 19・TypeScript・Vite・React Router |
| API | Go（REST API） |
| データベース | PostgreSQL 17（SQL のマイグレーション 0001〜0007） |
| ログイン | Amazon Cognito（認可コード＋PKCE。API が通行証 JWT の署名・期限などを確認） |
| AI | Claude API（Anthropic 公式の Go SDK） |
| 公開 | AWS Lightsail 1 台（東京）＋ Docker Compose（db・api・caddy） |
| https・配信 | Caddy（証明書を自動で取得） |
| メール | Amazon SES |
| 監視 | UptimeRobot（外から）・Lightsail のアラーム |
| テスト | Go のテスト・DB の SQL テスト・画面の単体テスト・e2e（ブラウザの自動確認） |

## AWS 構成図

```mermaid
flowchart LR
  user["使う人<br/>スマホ・PC"]
  dns["DNS（Vercel）<br/>A レコード → 固定 IP"]
  cognito["Amazon Cognito<br/>ログイン"]
  claude["Claude API<br/>棚卸しの原因の候補"]
  ses["Amazon SES<br/>メール通知"]
  mon["UptimeRobot<br/>＋ Lightsail アラーム"]
  mail["通知メール"]
  pc["開発者の PC<br/>build.ps1 で tar.gz"]
  s3["S3<br/>一時置き場"]

  subgraph ls["AWS Lightsail（東京・Ubuntu・固定 IP）"]
    subgraph dc["Docker Compose"]
      caddy["Caddy<br/>https・画面の配信"]
      api["API（Go）"]
      db[("PostgreSQL 17")]
    end
    cron["cron<br/>毎晩 backup.sh・毎朝 notify.sh"]
    snap["自動スナップショット<br/>毎日・7 日分"]
  end

  user -- 名前を調べる --> dns
  user -- "https（443）" --> caddy
  user -. ログイン .-> cognito
  caddy -- "/api/" --> api
  api --> db
  api -. 通行証の鍵を確認 .-> cognito
  api --> claude
  cron --> api
  api --> ses --> mail
  mon -- "/api/health を確認" --> caddy
  mon -- 止まったら --> mail
  pc --> s3 -- 署名付き URL で取得 --> ls
```

図の画像版（Word・PDF 用）：[docs/architecture.svg](docs/architecture.svg)／[docs/architecture.png](docs/architecture.png)

![AWS 構成図](docs/architecture.png)

## 構成の考え方

**費用を一番安く抑える**ことを選びました（2026-12-01 に運営者が決定）。小さなお店のアプリなので、止まらない大きな構成より、月額が決まっていて運用が軽いことを優先しています。

| 案 | 判断 |
| --- | --- |
| **A　Lightsail 1 台に Docker で載せる（採用）** | 月 7 ドル（約 1,100 円）で固定 IP・転送量込み。月額が決まっている。開発で使う Docker の形に近く、手順が少ない |
| B　EC2 ＋ CloudFront | A より高い（IP の代など）。作りが複雑。AWS の練習にはなるが、今回は費用を優先して見送り |
| C　RDS や Lambda | データベースだけで A より高い。見送り |

（根拠：[設計メモ](docs/superpowers/specs/2026-12-01-login-and-publish-design.md)。料金は 2026-12-01 に AWS 公式ページで確認）

そのほかの判断：

- **ログインは Cognito**：パスワードの保管と確認を AWS に任せる（月 1 万人まで無料）。ほかの自作アプリとも共通にできる。自分で登録はできないようにした。
- **ビルドは PC で行う**：メモリ 1GB のサーバーでビルドすると落ちるおそれがあるため。サーバーは Go の実行ファイルを入れるだけ。
- **安全**：開けるのは 80・443 だけ。DB（5432）と API（8080）は外に出さず、Caddy からだけつなぐ。SSH はブラウザの SSH だけに絞る。Caddy で CSP などの守りのヘッダーを付ける。パスワードなどは `.env.prod` にだけ置き、Git に入れない。
- **ファイルの送り方**：Lightsail のブラウザ SSH にはアップロードのボタンがないため、S3 を一時置き場にして、署名付き URL（30 分）で取る。終わったら S3 を空にして消す。
- **冗長化（複数台・自動切り替え）をしなかった理由**：お店 1 軒の規模で使うため、費用を抑えて 1 台にした。止まったときは、毎日のスナップショットから新しいサーバーを作って戻す（手順は docs/deploy.md の 7-3）

## 運用

手順は [docs/deploy.md](docs/deploy.md)（手順 1〜11）に、実際に公開したときの結果とあわせて書いています。

| 項目 | 内容 |
| --- | --- |
| バックアップ | ① 毎晩（日本時間 3:00）cron で `pg_dump`、7 日分を残す（[deploy/backup.sh](deploy/backup.sh)）。② Lightsail の自動スナップショット（毎日・7 日分） |
| 元に戻す手順 | ① 書き出し（.dump）から戻す：API を止める → `pg_restore --single-transaction` → API を動かす。② スナップショットから新しいサーバーを作る：固定 IP と DNS を付け直す |
| 監視と通知 | UptimeRobot が 5 分ごとに `/api/health`（DB まで確かめる）を見て、止まったらメール。Lightsail のアラーム（サーバー停止・CPU 高負荷）もメールで知らせる。止まったときの確認手順あり |
| 毎朝のメール | 日本時間 7:00 に、残り少ない商品を Amazon SES で送る（[deploy/notify.sh](deploy/notify.sh)） |
| 更新の手順 | PC で `build.ps1` → S3 経由で送って展開 → 新しい SQL があれば先に流す（先に控えを取る）→ `docker compose up -d --build` → Caddy を再起動 |
| 週 1 回の確認 | cron は失敗しても知らせてこないため、バックアップとメール通知のログを見る |
| 費用の止め方 | インスタンス・スナップショット・静的 IP を消す（残ると別に課金される）。手順は deploy.md の 9-3 |

## 開発の進め方

小さな繰り返しで、機能を 1 つずつ作りました（[docs/development-process.md](docs/development-process.md)）。

1. 設計書を書く（別の AI が「作れるか」を読んで、分からない所を洗い出す）
2. 小さなタスクに分けた計画を書く
3. **テストを先に書いて**作る
4. 作った AI とは別の AI が、ブランチ全体を点検する。直すものは、失敗するテストを書いてから直す
5. 全部のテストが通ったら、プルリクエストで main に取り込む

- **Issue とブランチ**：1 つの機能・1 つの点検の指摘を Issue 1 件にして、`feature/…` などのブランチで作り、プルリクエストで取り込む（直近は #49）。
- **テスト**：Go（26 ファイル）・DB の SQL（マイグレーションごと）・画面の単体テスト・型と書き方の確認（`tsc`・`oxlint`）・**e2e**（本物の API と確かめ専用の DB で、ブラウザを自動で操作）。
- **CI（GitHub Actions）**：まだ入れていません。取り込む前に手元で全部のテストを通しています。
- **AI の使い方**：Claude Code と一緒に作りました。何を作るかと、本番の操作（AWS・キー・支出上限）は自分で決めて行い、AI には設計書・テスト・実装・点検を任せています。秘密の情報は AI に見せません。

## 手元で動かす

画面・API・DB をすべて自分の PC で動かせます（ログインなしの開発モード）。手順とバージョンは [docs/setup.md](docs/setup.md) を見てください。

```powershell
docker compose up -d          # 開発用の DB（.env.example を .env にコピーして先にパスワードを決める）
pwsh backend/run-tests.ps1    # Go のテスト
pwsh frontend/e2e/run.ps1     # 画面の自動確認（e2e）
```

## ドキュメント

| ファイル | 中身 |
| --- | --- |
| [docs/requirements.md](docs/requirements.md) | 要件定義 |
| [docs/screens.md](docs/screens.md) | 画面の設計 |
| [docs/database.md](docs/database.md) | テーブルの設計 |
| [docs/business-rules.md](docs/business-rules.md) | 業務ルール・例外処理・ログイン |
| [docs/openapi.yaml](docs/openapi.yaml) | API の仕様 |
| [docs/deploy.md](docs/deploy.md) | AWS への公開・運用の手順書 |
| [docs/superpowers/specs/](docs/superpowers/specs/) | 機能ごとの設計メモ（判断の理由） |

公開中のアプリは、面接などでお見せできます（ログインが必要です）。
