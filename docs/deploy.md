# 公開の手順書：mise & しなものノートを AWS に載せる

- 日付：2026-12-02
- 対象：運営者（AWS・DNS の操作をする人）
- 置き方：AWS Lightsail 1 台（東京）に、データベース・API・画面を Docker で載せる。ログインは AWS Cognito。
- アドレス：`https://shinamono.mise-register.com/`
- 設計：docs/superpowers/specs/2026-12-01-login-and-publish-design.md

## 読む前に

- 上から順に行う。各手順に「費用」と「確かめ方」を書いた。**「確かめ方」が通ってから次へ進む。**
- 値は `<…>` の形で書いてある。本物の値（ID・キー・パスワード・IP アドレス・メール）は、この手順書にも、リポジトリにも、チャットにも書かない。
- AWS の画面の言葉は変わることがある。手順書と画面が違うときは、画面の意味に合わせて読み替える。
- 費用は目安。**金額は、操作するときの AWS の画面（確認画面・料金ページ）で必ず確かめる。**
- 用語
  - **Cognito（コグニト）**：AWS のログイン専用のサービス。パスワードの保管と確認を代わりにやってくれる。
  - **ユーザープール**：Cognito の利用者の名簿。
  - **Lightsail（ライトセール）**：AWS の、月額が決まっている小さなサーバーの貸し出し。
  - **DNS**：ドメイン名（`shinamono.mise-register.com`）を、サーバーの番号（IP アドレス）に結びつける電話帳。
  - **SSH**：遠くのサーバーを文字の命令で操作するしくみ。ここでは Lightsail の画面の中のブラウザで開く。
  - **Docker / Docker Compose**：アプリを「箱」に入れて動かす道具。Compose は複数の箱をまとめて動かす。
  - **cron（クーロン）**：サーバーに決まった時刻に仕事をさせるしくみ。

## 全体の流れ

| 手順 | 内容 | 場所 |
|---|---|---|
| 1 | Cognito を用意する | AWS コンソール |
| 2 | Lightsail のサーバーを作る | AWS コンソール・ブラウザの SSH |
| 3 | DNS に 1 行足す | Vercel |
| 4 | PC で公開用のファイルを作る | PC（PowerShell） |
| 5 | サーバーに載せて動かす | ブラウザの SSH |
| 6 | お店と店主を登録する | ブラウザの SSH |
| 7 | 控え（バックアップ）を用意する | ブラウザの SSH・AWS コンソール |
| 8 | 公開できたか確かめる | ブラウザ・PC |
| 9 | 2 回目からの更新・止め方 | 各所 |

---

## 手順 1　Cognito（ログイン）を用意する

### 1-1　ユーザープールを作る

AWS コンソールの右上のリージョンを「アジアパシフィック（東京）ap-northeast-1」にして、Cognito を開く。

- 新しいユーザープールを作る。2026-12-01 時点で、まだ無い（ほかの自作アプリも、あとでこれを使う）。
- 設定：
  - プラン：**Essentials**
  - アプリの種類：シングルページアプリ（SPA）または「公開クライアント」に近いもの
  - サインインの方法：ユーザー名（メールや電話は使わない）
  - **自分で登録できないようにする**（セルフサインアップをオフ）
  - 名簿への追加は管理者（運営者）だけが行う
- パスワードの決まり：作成画面に出ている**既定の内容を読み、結果を docs/business-rules.md の 7-3 の表に書く**（既定のままでよいか決める）。
- 費用：Essentials は月に 1 万人までのログインが無料（2026-12-01 に AWS 公式の料金ページで確認。期限なし）。**作成画面と料金ページで、今も同じか確かめる。**
- 確かめ方：ユーザープールの一覧に、作ったプールが出る。プールの画面に「ユーザープール ID」（`ap-northeast-1_` で始まる文字）が出る。これを `<ユーザープール ID>` として手元のメモに控える（チャットや Git には書かない）。

### 1-2　ドメイン（ログイン画面のアドレス）を決める

- 「ブランディング」または「ドメイン」の画面で、Cognito のドメインを作る。**Cognito のプレフィックス（前につく文字）を使う**（自分のドメインは使わない）。
- 形：`https://<プレフィックス>.auth.ap-northeast-1.amazoncognito.com`。プレフィックスは世界で 1 つだけの名前にする。
- ログイン画面が出ないとき：アプリのクライアントに、ログイン画面のスタイル（managed login のスタイル）が割り当てられているかを確かめる。
- 費用：Cognito のドメイン自体は無料の範囲。**画面に金額が出たら止めて、料金ページを確かめる。**
- 確かめ方：ドメインの一覧に出る。ログイン画面（managed login）を開くと、ユーザー名とパスワードの入力欄が出る。
- 日本語表示：ログイン画面の言語が日本語になるかを見る。**結果を docs/business-rules.md の 7-3 の表に書く。** 日本語にならなくても、先に進んでよい（英語のまま使う）。

### 1-3　アプリのクライアントを作る

ユーザープールの「アプリケーションクライアント」から作る。

| 項目 | 設定 |
|---|---|
| 種類 | **公開クライアント（クライアントシークレットなし）** |
| 許可する流れ | **authorization code（認可コード）のみ**。PKCE（盗み見されても使えない一時的な合言葉）を使う。ほかの流れ（implicit など）は外す |
| scope（取れる情報の範囲） | **openid・profile** の 2 つだけ（email は外す） |
| 許可するコールバック URL | `https://shinamono.mise-register.com/auth/callback` と `http://localhost:5180/auth/callback` |
| 許可するログアウト後の URL | `https://shinamono.mise-register.com/` と `http://localhost:5180/` |

- 費用：無料の範囲。
- 確かめ方：クライアントの画面で、上の表と同じになっている。「クライアント ID」が出る。これを `<クライアント ID>` として控える。

### 1-4　店主のアカウントを作り、sub を控える

- ユーザープールの「ユーザー」から、店主のユーザーを作る（ユーザー名は `<ログイン ID>`、仮のパスワードは運営者が自分で決めて入れる。**チャットには書かない**）。
- 店主が最初にログインするときに、パスワードの変更を求められることがある。
- 作ったユーザーの画面にある「ユーザー ID（sub）」を、`<店主の sub>` として控える。形は `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`。手順 6 で使う。
- ログインをユーザー名で行うので、店主は自分でパスワードを再設定できない（メールや電話を使わないため）。忘れたときは、運営者が Cognito のコンソールでパスワードを再設定する。
- 費用：無料の範囲。
- 確かめ方：ユーザーの一覧に出て、状態が「確認済み」または「パスワード変更が必要」になっている。

---

## 手順 2　Lightsail のサーバーを作る

### 2-1　サーバーを作る

AWS コンソールで Lightsail を開く。

- 「インスタンスの作成」で：
  - リージョン：**東京（ap-northeast-1）**
  - プラットフォーム：**Linux/Unix**
  - 設計図（OS）：**OS のみ → Ubuntu の LTS**（いちばん新しい「LTS」と付くもの）
  - アーキテクチャ：**x86_64**（`build.ps1` が x86 向けに作るため。Arm は選ばない）
  - プラン：**月 7 ドル**（メモリ 1GB・ディスク 40GB。固定 IP の代と転送 2TB を含む）
  - 名前：`shinamono`
- 費用：**月 7 ドル（約 1,100 円。2026-12-01 に AWS 公式ページで確かめた目安）**。作成を押す前の確認画面で、金額を確かめる。止めるまで毎月かかる。
- 確かめ方：インスタンスの状態が「実行中」になる。

### 2-2　固定 IP を付ける

- 「ネットワーク」→「静的 IP の作成」で、このインスタンスに付ける。
- 費用：インスタンスに付けているあいだは無料（月 7 ドルのプランに含まれる）。**付けずに放っておくと有料になるので、必ず付ける。** 画面で確かめる。
- 確かめ方：インスタンスの画面に静的 IP が出る。これを `<固定 IP>` として控える（手順 3 で使う）。

### 2-3　ファイアウォールを決める

Lightsail のファイアウォールは、IPv4 用と IPv6 用が別々にある。**両方とも**同じ設定にする（IPv6 を放っておくと、22 番が世界中に開いたままになる）。

先に、2-1 で選んだプランが**デュアルスタック（IPv4 と IPv6 の両方が使えるもの）**であることを、画面で確かめる。**IPv6 のみのプランは選ばない**（手順 3 の A レコードと https の証明書に IPv4 が要るため）。

インスタンスの「ネットワーク」→「IPv4 ファイアウォール」で、ルールを次のとおりにする。続けて、同じ画面の IPv6 ファイアウォールのタブでも、同じ 3 つのルールにする（IPv6 のタブの表示は画面で確かめる）。

| 種類 | ポート | 許可する相手 |
|---|---|---|
| HTTP | 80 | すべて |
| HTTPS | 443 | すべて |
| SSH | 22 | **「Lightsail のブラウザの SSH」だけ**（画面の選択肢で、ブラウザの SSH に限る設定にする。「すべて」のままにしない） |

- ほかのルール（5432 など）は作らない。**5432（データベース）と 8080（API）は、絶対に開けない。**
- 費用：無料。
- 確かめ方：IPv4・IPv6 のどちらのタブも、ルールの一覧が上の 3 つだけになっている。

### 2-4　Docker を入れる

インスタンスの画面の「接続」から、ブラウザの SSH を開く。次を順に貼って実行する。**Ubuntu 標準の `docker.io` は使わない。** 公開用のビルドが BuildKit（Docker の新しいビルドのしくみ。`COPY --chmod` に必要）を使うので、Docker 公式の apt リポジトリ（ソフトの配布元）から入れる。

```bash
sudo apt-get update
sudo apt-get install -y ca-certificates curl
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}") stable" | sudo tee /etc/apt/sources.list.d/docker.list > /dev/null
sudo apt-get update
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo usermod -aG docker $USER
```

- 最後の行で、今のユーザーを `docker` グループに入れる（`sudo` なしで docker を使うため。**cron で動かす `backup.sh` のユーザーも、このグループに入っている必要がある**）。入れたあと、ブラウザの SSH の画面を一度閉じて開き直す。
- 手順が Docker 公式と違っていたら、公式の「Install Docker Engine on Ubuntu」の手順に合わせる（最新の書き方はそちらが正しい）。
- 費用：無料。
- 確かめ方：開き直した SSH で次を実行して、どちらも番号が出る。エラーにならない。

```bash
docker --version
docker compose version
```

---

## 手順 3　DNS に 1 行足す（Vercel）

- Vercel の「Domains」で `mise-register.com` を開き、DNS レコードに次を 1 行足す。ブログ側の設定には触れない。

| Type | Name | Value |
|---|---|---|
| A | `shinamono` | `<固定 IP>` |

- 費用：無料（ドメインはすでに持っているものの下に足すだけ。新しく買わない）。
- 確かめ方：PC の PowerShell で次を実行し、答えが `<固定 IP>` になる（広がるまで数分〜数十分かかることがある。ならなければ待つ）。

```powershell
Resolve-DnsName shinamono.mise-register.com
```

---

## 手順 4　PC で公開用のファイルを作る

サーバーは小さいので、ビルド（画面と API の組み立て）は PC でする。

1. `deploy/.env.build.example` を `deploy/.env.build` にコピーして、値を入れる（Git に入れない）。

```
VITE_AUTH_MODE=cognito
VITE_COGNITO_DOMAIN=https://<プレフィックス>.auth.ap-northeast-1.amazoncognito.com
VITE_COGNITO_CLIENT_ID=<クライアント ID>
```

2. リポジトリの場所で実行する。

```powershell
pwsh deploy/build.ps1
```

- 費用：無料。
- 確かめ方：最後に「できました：shinamono-<日時>.tar.gz（○ MB）」と出て、`deploy/out/` にファイルができる。値が足りないと、ビルドが理由を出して止まる。
- tar.gz の中身（直下）：`api`（API の実行ファイル）・`web/`（画面）・`compose.prod.yaml`・`Caddyfile`・`backend.Dockerfile`・`migrations/`（0001〜0003 の SQL）・`backup.sh`・`.dockerignore`。**`.env.prod` は入っていない**（サーバーの中だけに置く）。

---

## 手順 5　サーバーに載せて動かす

### 5-1　ファイルを送って展開する

1. Lightsail のブラウザの SSH を開き、右上のアップロードの機能で、手順 4 の `shinamono-<日時>.tar.gz` を送る（ホームフォルダーに入る）。使えないときは、ファイルを Lightsail の画面から別の方法で送る（鍵を PC に置く方法になるので、先に運営者に相談する）。
2. 展開する。

```bash
mkdir -p ~/shinamono
tar -xzf ~/shinamono-<日時>.tar.gz -C ~/shinamono
cd ~/shinamono
ls
```

- **毎回、同じフォルダー（`~/shinamono`）に展開する。`.env.prod` もこのフォルダーに置いたままにする。** フォルダーを変えると、cron の場所がずれる。compose の `name: shinamono` でデータの置き場所（ボリューム）の名前は固定してあるが、`.env.prod` は展開先に無いと動かない。
- 費用：無料。
- 確かめ方：`ls` に `api`・`web`・`compose.prod.yaml`・`Caddyfile`・`backend.Dockerfile`・`migrations` が出る。

### 5-2　`.env.prod` を作る

```bash
cd ~/shinamono
nano .env.prod
```

次の 5 行を書く（`nano` は、Ctrl+O → Enter で保存、Ctrl+X で閉じる）。見本は `deploy/.env.prod.example`。

```
POSTGRES_PASSWORD=<長くランダムなパスワード>
DATABASE_URL=postgres://sorosoro:<同じパスワード>@db:5432/sorosoro?sslmode=disable
COGNITO_REGION=ap-northeast-1
COGNITO_USER_POOL_ID=<ユーザープール ID>
COGNITO_CLIENT_ID=<クライアント ID>
```

- パスワードは**長く（30 文字以上）、ランダムに**する。URL の中に入るので、`@ : / ? # %` などの記号は使わず、英数字だけにすると間違えにくい。
- `POSTGRES_PASSWORD` と、`DATABASE_URL` の中のパスワードは同じにする。
- `AUTH_MODE` は書かない（compose が `cognito` と決めている。書いても compose の指定が勝つ）。
- 他の人が読めないようにする：`chmod 600 .env.prod`
- 費用：無料。
- 確かめ方：`ls -l .env.prod` の先頭が `-rw-------`。`cat` で中身を画面に出さない（ほかの人が画面を見ているかもしれない）。

### 5-3　動かす

```bash
cd ~/shinamono
docker compose -f compose.prod.yaml up -d --build
```

- 初回は、データベースの箱を作って、`migrations/` の SQL（0001〜0003）が自動で流れる。API の箱は、送った `api` を入れるだけなので速い。
- **注意：SQL が自動で流れるのは、データベースが最初に作られるときだけ。** 将来 0003 以降の SQL を足したときは、自動では流れない。手で流す（手順 9-2）。
- 費用：無料（サーバーの月額に含まれる）。
- 確かめ方：

```bash
docker compose -f compose.prod.yaml ps
docker compose -f compose.prod.yaml logs api | tail -n 5
```

`db`・`api`・`caddy` の 3 つが `running`（db は `healthy`）。api のログに、起動したことと `cognito` の動き方が出る。caddy は、初回に https の証明書を自動で取る（DNS が手順 3 で通っていて、80 と 443 が開いていることが条件）。取れないときは `docker compose -f compose.prod.yaml logs caddy` で理由を見る。

---

## 手順 6　お店と店主を登録する

ログインできても、この登録がないと「このアカウントにはお店が登録されていません」（403）になる。1 回だけ行う。

```bash
cd ~/shinamono
docker compose -f compose.prod.yaml exec db psql -U sorosoro -d sorosoro
```

つながったら、次の 2 つを順に貼る。

```sql
INSERT INTO shops (name) VALUES ('<お店の名前>') RETURNING id;
```

出てきた id（数字）を `<上の id>` に入れて：

```sql
INSERT INTO shop_users (user_sub, shop_id) VALUES ('<店主の sub>', <上の id>);
```

終わったら `\q` で抜ける。

- 見本のデータ（schema.sql の末尾のお店・商品）は本番に入れない。
- 費用：無料。
- 確かめ方：

```sql
SELECT s.id, s.name, u.user_sub FROM shops s JOIN shop_users u ON u.shop_id = s.id;
```

1 行が出て、`user_sub` が手順 1-4 で控えた `<店主の sub>` と同じ。

---

## 手順 7　控え（バックアップ）を用意する

控えは 2 つ。どちらも作る。

- 毎晩：データベースの中身を、サーバーのディスクに書き出す（7 日分を残す）。
- 毎日：Lightsail の自動スナップショット（ディスクまるごとの控え）。

### 7-1　毎晩の書き出し（cron）

まず、手で 1 回動かして確かめる。

```bash
bash ~/shinamono/backup.sh
ls -l ~/backups
```

- `shinamono-<日付>.dump` ができて、「バックアップしました：…」と出れば成功。
- 動かないときは、`docker` グループに入っているかを確かめる（`id` に `docker` が出る）。

次に、cron に登録する。

```bash
crontab -e
```

開いた画面の最後に、1 行足す（毎晩、日本時間の午前 3 時。サーバーの時計は UTC なので、UTC の 18 時 ＝ 日本の午前 3 時になる）。

```
# UTC 18:00 = 日本時間 03:00
0 18 * * * bash /home/<ユーザー名>/shinamono/backup.sh >> /home/<ユーザー名>/backups/cron.log 2>&1
```

- **`bash` を付けて呼ぶ**（Windows で作った tar.gz は、実行できる権限が消えていることがあるため。`./backup.sh` の形にしない）。
- **cron を動かすユーザーは、`docker` グループに入っている**こと（手順 2-4）。
- `<ユーザー名>` は、`echo $USER` で出る名前。
- 費用：無料。ディスクの 40GB の中に置く（7 日分。小さなデータなので、ほとんど場所を取らない）。
- 確かめ方：翌日、`ls -l ~/backups` に新しい `.dump` ができている。`~/backups/cron.log` に「バックアップに失敗しました」が無い。
- **週に 1 回、`ls -l ~/backups` を見て、新しい `.dump` が毎日できているかを確かめる。** cron は失敗しても何も知らせてこない（静かに止まる）ので、自分で見に行く。

### 7-2　Lightsail の自動スナップショット

- インスタンスの「スナップショット」から、**自動スナップショットをオン**にする。時刻は夜。**7 日分**残す設定にする。
- 費用：**スナップショットは使った容量に応じて料金がかかる。画面と Lightsail の料金ページで、月いくらになるか確かめる**（この手順書では金額を決めない）。
- 確かめ方：翌日以降、スナップショットの一覧に自動で作られたものが出る。

### 7-3　元に戻す手順（2 つ）

**公開する前に、1 を 1 回、練習してやってみる**（要件 7 章）。

**1　書き出し（.dump）から戻す（データを間違えて消した・壊したとき）**

```bash
cd ~/shinamono
ls ~/backups                       # 戻したい日のファイルを選ぶ
docker compose -f compose.prod.yaml stop api
docker compose -f compose.prod.yaml exec -T db pg_restore -U sorosoro -d sorosoro --single-transaction --clean --if-exists --no-owner < ~/backups/shinamono-<日付>.dump
docker compose -f compose.prod.yaml start api
```

- 戻している間にお店の人が書き込まないよう、先に api を止める。`--single-transaction` は、途中で失敗したときに半分だけ戻った状態にならず、元のままになるようにする指定。戻したあとで api をもう一度動かす。
- 今のデータは、書き出しの時点のものに置き換わる（`--clean` で一度消してから入れる）。
- 確かめ方：画面にログインして、商品が戻っている。

**2　スナップショットから新しいサーバーを作る（サーバーが壊れた・消したとき）**

1. Lightsail の「スナップショット」から、戻したいものを選び「新しいインスタンスを作成」。リージョン・プラン（月 7 ドル）・x86 を同じにする。
2. 新しいサーバーに固定 IP を付けなおし、ファイアウォールを手順 2-3 と同じにする。
3. Vercel の DNS の A レコードの値を、新しい `<固定 IP>` に直す。
4. ブラウザの SSH で `cd ~/shinamono && docker compose -f compose.prod.yaml up -d` を実行する（`.env.prod` も控えの中にある）。

- 費用：新しいインスタンスの分が、元と同じだけかかる。古いほうは、不要になったら消す（二重に払わない）。
- 確かめ方：手順 8 の項目が通る。

---

## 手順 8　公開できたか確かめる

| 項目 | やり方 | 期待する結果 |
|---|---|---|
| https で開く | ブラウザで `https://shinamono.mise-register.com/` | トップページが出る。鍵のマークが付く |
| http が https に移る | `http://shinamono.mise-register.com/` を開く | 自動で https に変わる |
| ログイン → 追加 → ログアウト | ［ログイン］→ 店主のユーザー名とパスワード → 商品一覧が出る → 商品を 1 つ追加（架空のもの）→ ［ログアウト］ | トップページに戻る。戻ったあとに商品一覧のアドレスを開くと、トップページに戻される |
| スマホでも | スマホのブラウザで同じことをする | 同じように動く |
| データベースに外から届かない | PC の PowerShell で `Test-NetConnection shinamono.mise-register.com -Port 5432` | 失敗する（`TcpTestSucceeded : False`） |
| API に外から直接届かない | `Test-NetConnection shinamono.mise-register.com -Port 8080` | 失敗する（`TcpTestSucceeded : False`） |
| ログインなしでは API が使えない | PowerShell で `curl.exe -i https://shinamono.mise-register.com/api/products` | `401`。本文に `UNAUTHORIZED` |
| ログインしても、お店が無い人は入れない | お店を登録していないユーザーでログインする（確かめ用の 2 人目のユーザーを、手順 1-4 の要領で作る。手順 6 の登録はしない） | 「このアカウントにはお店が登録されていません」（403） |

- 費用：無料。
- 試しに入れた商品は、確かめたあとで販売終了にする（削除の機能は無い）か、必要なら最初に戻す（手順 7-3 の 1 で、試す前の書き出しから戻す）。**本物のお店の商品を入れる前に済ませる。**

---

## 手順 9　2 回目からの更新・止め方

### 9-1　更新のしかた（公開し直す）

1. PC で `pwsh deploy/build.ps1`（手順 4）。新しい tar.gz ができる。
2. ブラウザの SSH にアップロードする（手順 5-1 の 1）。
3. 同じフォルダーに展開して、動かし直す。

```bash
cd ~/shinamono
tar -xzf ~/shinamono-<日時>.tar.gz -C ~/shinamono   # web フォルダーは消さずに、上書きで展開する
docker compose -f compose.prod.yaml up -d --build
docker compose -f compose.prod.yaml restart caddy
```

- **新しい SQL（0003 以降）が入った更新では、展開のあと・`up -d --build` の前に、手順 9-2 で SQL を流す。** 先に新しい API を動かすと、表がないためにログイン後の全画面が使えなくなる（新しい表は前の API が動いていても困らない）。

- **`web` フォルダーを `rm -rf` で消さない。** Caddy は `./web` をそのまま見ているので、フォルダーを消して作り直すと、Caddy が古い（空の）フォルダーを見たままになり、全部のアドレスが 404 になる。展開は上書きでよい（フォルダーは残る）。
- 最後の `restart caddy` は、画面のファイルや `Caddyfile` の変更を Caddy に読み直させるために毎回行う（`up -d --build` は api だけを作り直すため）。
- **毎回同じフォルダーに展開する。`.env.prod` は置いたまま。** 古い tar.gz は、確かめたあとで `rm ~/shinamono-<古い日時>.tar.gz` で消す（ディスクの節約）。
- 費用：無料。
- 確かめ方：手順 8 の表のうち、「https で開く」と「ログイン → 追加 → ログアウト」を行う。

### 9-2　データベースの表を変えるとき（0003 以降の SQL）

- SQL が自動で流れるのは、データベースが最初に作られるときだけ。**将来、`database/migrations` に 0003 以降が増えたら、手で流す。**
- （2026-12-03）0003_stocktake.sql（棚卸し）は `build.ps1` の一覧に足してある。0001・0002 だけで作ったサーバーでは、下の手順で `migrations/0003_stocktake.sql` を 1 回だけ流す。**順番は「展開 → 控え → SQL → `up -d --build`」**（9-1 の 3 の前に行う）。
- （2026-12-05）0005_product_icon.sql（商品の絵の欄）も `build.ps1` の一覧に足してある。0003 までで作ったサーバー・開発用のデータベースでは、同じ手順で `migrations/0005_product_icon.sql` を 1 回だけ流す（0004 は AI の作業のブランチの番号で、まだない）。
- （2026-12-07）0006_feedback3.sql（記録の種類「破損」・記録の売値と仕入れ価格の列）も `build.ps1` の一覧に足してある。0005 までで作ったサーバー・開発用のデータベースでは、同じ手順で `migrations/0006_feedback3.sql` を 1 回だけ流す。流すと、今までの出荷の記録に商品の今の値段が入る。**API を新しくする前に流す**（流さずに新しい API を動かすと、入出荷・売上が 500 のエラーになる）。**流す前に `docker compose -f compose.prod.yaml stop api` で古い API を止める**（流してから `up -d --build` までの間に古い API で出荷を記録すると、その記録の値段が空のまま残り、その月の売上から外れるため）。止めている間は画面が使えないので、お店が使っていない時間に行う。
- 開発用のデータベース（`compose.yaml` の箱がもうある PC）も、同じく 0003 を手で 1 回流す。
- まず `build.ps1` の中の `foreach ($m in ...)` の一覧に、新しい SQL のファイル名を足してから、手順 9-1 で送る（足さないと tar.gz に入らない）。
- 送って展開したあと、サーバーで 1 回だけ流す。**流す前に、手順 7-1 の `bash ~/shinamono/backup.sh` で控えを取る。**

```bash
cd ~/shinamono
docker compose -f compose.prod.yaml exec -T db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1 < migrations/000N_<名前>.sql
```

- `000N_<名前>.sql` は、流したいファイル名に変える。同じ SQL を 2 回流さない。
- 0003 からの SQL は、中で `BEGIN;` ～ `COMMIT;` の 1 つのまとまりにしてある。`ON_ERROR_STOP=1` と合わせて、途中でエラーになったら止まり、何も変わらない（半分だけ入らない）。エラーが出たら、そのまま次へ進まず、原因を調べる。
- 確かめ方：エラーが出ない。`docker compose -f compose.prod.yaml exec db psql -U sorosoro -d sorosoro -c "\dt"` で、表が思ったとおりになっている。

### 9-3　止め方・費用を止める方法

- **一時的に止める（データは残す）**：`cd ~/shinamono && docker compose -f compose.prod.yaml stop`。ただし、**Lightsail のサーバーの月額は止まらない**（インスタンスが残るかぎり、止めていても月 7 ドルがかかる）。
- **費用を止める**：インスタンスを**削除**する。先に次をする。
  1. 必要なデータの書き出しを PC に取っておく（`~/backups/` の `.dump` を、ブラウザの SSH のダウンロードで取る。本物のお店のデータなので、PC の保管場所に注意する）。
  2. Lightsail の**スナップショット**と**静的 IP**も消す（残っていると、別に料金がかかる）。
  3. Vercel の DNS の A レコード（`shinamono`）を消す。
  4. 必要なら、Cognito のユーザープールも消す（ほかの自作アプリが使っているなら、消さない）。無料の範囲なら、残しても費用はかからないが、料金ページで確かめる。
- 確かめ方：翌月の請求（AWS コンソールの「請求」）で、Lightsail の項目が増えていない。

---

## 困ったとき

| 症状 | 見る場所 |
|---|---|
| https が開かない・証明書のエラー | 手順 3 の `Resolve-DnsName` が固定 IP を返すか。ファイアウォールの 80・443。`docker compose -f compose.prod.yaml logs caddy` |
| ログイン画面から戻ってこない | 手順 1-3 のコールバック URL が、一文字も違わず登録されているか |
| ログインできたのに「お店が登録されていません」 | 手順 6 の `shop_users` の `user_sub` が、Cognito のユーザーの sub と同じか |
| 画面は出るが商品が出ない（ログインの期限切れの表示） | 手順 5-2 の `COGNITO_USER_POOL_ID`・`COGNITO_CLIENT_ID` が、手順 4 のビルドのクライアント ID と同じか。api のログ |
| api が起動しない | `docker compose -f compose.prod.yaml logs api`。`.env.prod` の 5 行がそろっているか |
| バックアップが動かない | `bash ~/shinamono/backup.sh` を手で動かして、エラーを見る。`docker` グループ（手順 2-4） |
