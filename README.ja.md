<p align="center">
  <img src="assets/logo/icon.png" width="128" height="128" alt="climenole: グランヴィルが描いたラピュータの叩き役のうち、袋のついた棒をかついだ叩き役と、その袋が耳元に届いた主人の部分">
</p>

<h1 align="center">climenole</h1>

<blockquote>
  <p>それから、召使の服装をした男たちは、短い棒の先に、膀胱をふくらませたものをつけて持ち歩いています。そんな男たちも、だいぶいました。これはあとで知ったのですが、この膀胱の中には、乾いた豆と小石が少しばかり入っています。</p>
  <p>ところで、彼等は、この膀胱で、傍に立っている男の口や耳を叩きます。これは、この国の人間は、いつも何か深い考えごとに熱中しているので、何か外からつゝいてやらねば、ものも言えないし、他人の話を聞くこともできないからです。そこで、お金持は、<strong>叩き役</strong>を一人、召使としてやとっておき、外へ出るときには、必ずついて行きます。</p>
  <p align="right">— スウィフト『ガリバー旅行記』第三部 ラピュータ（原民喜 訳）</p>
</blockquote>

<p align="center">
  <strong>考えごとに没頭しているあなたの肩を、Claude の代わりに叩きます。<br>作業が終わったら、失敗したら、あなたの返事を待ち始めたら。</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/go-%E2%89%A51.27-00ADD8" alt="Go ≥ 1.27">
  <img src="https://img.shields.io/badge/platform-macOS%2013%2B-lightgrey?logo=apple" alt="macOS 13+">
  <img src="https://img.shields.io/badge/MCP-notify-3478f6" alt="MCP: notify">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue.svg" alt="License: AGPL-3.0"></a>
  <a href="https://goa.design"><img src="assets/badges/built-with-goa.svg" alt="Built with Goa"></a>
  <a href="https://goa.design/docs/2-goa-ai/"><img src="assets/badges/built-with-goa-ai.svg" alt="Built with Goa-AI"></a>
</p>

<p align="center">
  <a href="README.md">English</a> | 日本語
</p>

---

climenole は、Claude Code からの通知を Mac で受け取るメニューバーアプリです。Claude は MCP の道具 `notify` を呼ぶだけ。climenole が、その重さに合わせて、通知センター・画面右上のバナー・画面の縁の光・音・読み上げのどれで知らせるかを決めます。

<p align="center">
  <img src="assets/images/hero-ja.svg" width="820" alt="Claude が git push の許可を待ち始めると、画面の縁が青く光り、右上に「Waiting for you」のバナーが出て、Ping の音が鳴る">
</p>

## なぜ climenole か

Claude に長い作業を頼んで別の窓に移ると、終わったことにも、許可を求めて止まっていることにも気づけません。ターミナルのベルは、窓が隠れていれば聞こえません。

- **Claude が自分で知らせる** — MCP の instructions で「長い作業の終わり、失敗、ユーザーを待ち始めたときに一度だけ」と伝えています。メッセージは Claude が書くので、何が起きて何をしてほしいかが一目で分かります
- **重さで知らせ方が変わる** — 終わっただけなら通知と音、許可を待っているならクリックするまで残るバナーと画面の光。どのセッションからかは `source`（プロジェクト名）で分かります
- **手を止めない** — バナーと光はフォーカスを奪わないパネルです。入力中のキーを取らず、光はクリックを素通りさせます。フルスクリーンのアプリの上にも、どのデスクトップにも出ます
- **フックでも確実に** — Claude Code の `Notification` / `Stop` フックから `climenole hook` を呼べば、Claude が道具を呼び忘れても知らせます。同じ通知が 3 秒以内に重なれば 1 回にまとめます

```mermaid
flowchart LR
  C["🤖 Claude Code"] -->|"MCP: notify"| S
  H["🪝 フック · ⌨️ CLI"] -->|"REST"| S
  subgraph A["🎈 climenole（メニューバー）"]
    S["127.0.0.1:7320"] --> L{"level"}
  end
  L --> N["🔔 通知センター"]
  L --> B["🪧 バナー"]
  L --> F["✨ 画面の光"]
  L --> P["🔊 音 · 🗣️ 読み上げ"]
```

## 知らせ方

| level | いつ | 知らせ方 | 音 |
|---|---|---|---|
| ⬜ `info` | そのほか | 通知センター | — |
| 🟩 `success` | 作業が終わった | 通知センター · 音 | Glass |
| 🟨 `warning` | 気にしてほしい | バナー · 音 | Funk |
| 🟥 `error` | 失敗した | 残るバナー · 音 · 画面の光 | Basso |
| 🟦 `attention` | 返事や許可を待っている | 残るバナー · 音 · 画面の光 | Ping |

バナーをクリックすると確認済みになり、「5 分後」「15 分後」のボタンでスヌーズすると、その時間のあとにもう一度知らせます。確認済みになった通知（フックや Claude が済みにしたものも）のバナーは消えます。

**確認されるまで知らせ直す**: ユーザーの判断がないと先に進めず、しかも急ぐとき（本番の操作の承認待ちなど）は、Claude が `repeat` を付けて送ります。確認済みになるか期間が過ぎるまで、間隔ごとに知らせ直します。2 回目からは画面の光、3 回目からは読み上げが加わります。間隔は 1〜60 分、期間は最長 120 分で、同時に繰り返せるのは 3 件までです。

```json
{ "message": "本番のマイグレーションの承認を待っています", "level": "attention", "repeat": { "every_minutes": 10, "for_minutes": 60 } }
```

**しばらく静かに**: 会議中などは、メニューの「しばらく静かに」（30 分・1 時間・2 時間・朝 9 時まで）か `climenole quiet 1h` で、通知を止められます。その間の通知は履歴に残り、繰り返しやスヌーズも知らせません。明けたときに、まだ確認されていないものを「静かにしている間に N 件の通知がありました」とまとめて 1 回知らせます。アプリを再起動しても続き、メニューバーの風船の横に `z` が付きます。Claude には notify の結果の `muted` と `quiet_until` で、届かなかったことが分かります。解除するまで止める「ミュート」もあります。

`channels`（`notification` / `banner` / `flash` / `sound` / `speech`）と `sound` を渡せば、その通知だけ知らせ方を変えられます。level ごとの既定は[設定](#設定)で変えられます。通知センターが許可されていないときは、通知の代わりにバナーで知らせます。 macOS の `speech` はシステムの声で読みます。システムと違う言語の文（日本語の Mac で英語の文など）は、その言語の声（Samantha、Kyoko）で読みます。

## 設定

知らせ方は `~/.config/climenole/config.yaml` で変えられます（`$XDG_CONFIG_HOME/climenole/config.yaml`。`CLIMENOLE_CONFIG` で別の場所も）。書かなかった項目は既定のままです。書き換えれば、アプリも `climenole serve` も再起動なしで反映します。

```yaml
levels:
  success:
    channels: [sound]                          # 終わったら音だけ
  attention:
    channels: [banner, sound, flash, speech]   # 待っているときは読み上げも
    sound: Hero
  info:
    channels: []                               # info は履歴に残すだけ

banner:
  seconds: 15                                  # 残らないバナーの表示秒数（既定は 8）
  screen: primary                              # メニューバーのある画面に出す（既定は mouse: マウスのある画面）
```

ディスプレイが複数あるときは、光はすべての画面の縁に、バナーはマウスのある画面に出ます。

```sh
climenole config -init   # 例を書き出す
climenole config         # 設定を確かめ、level ごとの知らせ方を表示する
```

誤りのある設定（知らない項目、存在しないチャンネルや音）は使わず、前の設定のまま動きます。アプリはメニューに、`climenole serve` はログに理由を出します。

### TODO

ユーザーがすることのある `error` と `attention` の通知は、確認するまで TODO になります。メニューの **TODO (N)…** で窓を開くと一覧が出ます。済んだらチェックを付け、行をクリックすると通知の来たアプリに戻ります。メニューバーの風船の横に、残っている数が出ます。TODO は `~/.local/state/climenole/todos.json` に保存され、再起動しても残ります。済んだものは 3 日間、下に残ります。

窓の右上の 📌 で、窓をほかのアプリより手前に出したままにできます。

MCP の instructions で、Claude にはこれらの通知に `todo`（ユーザーにしてほしいことを、チェックを付けられる短い文で。例:「マイグレーションの計画を見て承認する」）を付けるよう頼んでいます。`todo` は TODO の項目とバナーの見出しになり、その下に `message`（何が起きたか）が出ます。フックから来る通知には `todo` がないので、message を出します。

**Raycast から**: [`raycast/`](raycast) の拡張のコマンド **TODOs and Sessions** は、残っている TODO を source ごとに一覧し、そのあとに Claude のセッションを状態ごとに続けます。TODO では、Enter で通知をクリックしたときと同じようにセッションに戻り、⌘D で済みにし、⌘S でスヌーズします。開いている TODO があるセッションは、TODO のほうにだけ出ます。セッションは、待っているもの（いちばん長く待っているものが先）、失敗したもの、止まっているもの、作業中のもの、終わったものの順で、待っているものには何を待っているかと、何分待っているかが出ます。同じディレクトリで 2 つ動いているときは、どこで動いているかも出ます。Enter でそのセッションに戻ります。⌘D は、終わったことを知らせずに終わったセッション（kill された、`SessionEnd` フックを入れる前に終わった）を、未確認の TODO ごと一覧から消します。状態はフックから分かるので、[フック](#フックでも知らせる)を入れておいてください。12 時間何も来なかったセッションは消えます。Raycast Store にはありません。Raycast が入っていれば、[インストールスクリプト](#はじめかた)が読み込むかを尋ねます。`-raycast` を付けると尋ねずに読み込みます（ほかの Mac でも `curl … | sh -s -- -raycast`）。Node.js 22 以上が要り、スクリプトは `PATH`、nodebrew、nvm、Homebrew から探します。Raycast はビルドした拡張を自分で持つので、チェックアウトは消してもかまいません。手で読み込むときは、チェックアウトで:

```sh
cd raycast && npm install && npm run dev   # Raycast に読み込む。Ctrl-C で止めても、コマンドは残る
```

更新するときは、インストールスクリプトを `-raycast` を付けてもう一度実行します（または `git pull` して上のコマンド）。

REST API の `GET /api/todos`・`POST /api/notifications/{id}/go-back`・`GET /api/sessions`・`POST /api/sessions/go-back` を使います。セッションに戻るには、climenole のアプリ（`climenole serve` ではなく）と、フックが知らせるセッションの居場所が要ります。

### 離席中はスマホへ転送する

climenole は自分では Mac の外に何も送りません。コマンドを書いておくと、Mac が 5 分使われていないときに、`error` と `attention` の通知でそのコマンドを実行します。転送先は [ntfy](https://ntfy.sh)、Pushover、Slack の Webhook など、コマンドで送れるものなら何でも使えます。

```yaml
forward:
  command: curl -fsS -H "Title: $CLIMENOLE_TITLE" -d "$CLIMENOLE_MESSAGE" https://ntfy.sh/<長いランダムなトピック>
  levels: [error, attention]   # 既定
  away_minutes: 5              # 0 ならいつでも転送する
```

- 通知の中身は環境変数 `CLIMENOLE_ID`・`CLIMENOLE_LEVEL`・`CLIMENOLE_TITLE`・`CLIMENOLE_MESSAGE`・`CLIMENOLE_TODO`・`CLIMENOLE_SOURCE`・`CLIMENOLE_AT` で渡します。`"$CLIMENOLE_MESSAGE"` のように引用符で囲んで使ってください。文字列がコマンドに埋め込まれることはありません
- コマンドはホームディレクトリで `/bin/sh -c` で実行します（Windows では PowerShell で実行するので、`$env:CLIMENOLE_MESSAGE` のように書きます）。1 つずつ順に、最長 1 分です。`channels: []` の level も転送します。ミュート中・しばらく静かにしている間は転送しません
- Claude の書いた内容が Mac の外に出ます。見られて困る内容がありうるなら、タイトルだけ送ってください。ntfy.sh のトピックは名前を知っていれば誰でも読めるので、長くランダムな名前にしてください。コマンドに秘密が含まれるなら設定ファイルを `chmod 600` に。`climenole config` は、ほかの人が読めるときに警告します

## はじめかた

**1. アプリを入れる**

アプリはまだ配布していません。インストールスクリプトがソースからビルドし、`climenole` コマンドと一緒に `/Applications` に入れて起動します。もう一度実行すれば、両方を更新します。Go 1.27 以上、git、Xcode Command Line Tools が要ります。

```sh
curl -fsSL https://raw.githubusercontent.com/ikawaha/climenole/main/app/install.sh | sh
```

クローンしたリポジトリで、スクリプトを読んでから `./app/install.sh` を実行してもかまいません。`-user` を付けると `~/Applications` に入れます。Raycast が入っていれば、[Raycast の拡張](#todo)も読み込むかを尋ねます。`-raycast` で尋ねずに読み込み、`-no-raycast` で尋ねません。ref を渡すと（`sh -s -- main`）ビルドするものを選べます。既定は最新のリリースで、リリースがまだないうちは `main` です。

メニューバーに叩き役が現れ、`127.0.0.1:7320` で MCP サーバーを開きます。メニューには、最近の通知、ミュート、試しの通知、登録コマンドのコピー、ログイン時の起動があります。通知センターを使うには、システム設定 › 通知 で climenole を許可してください。

**2. Claude Code に登録する**

```sh
climenole mcp -add
# = claude mcp add --transport http --scope user climenole http://127.0.0.1:7320/mcp
```

**3. 試す**

```sh
climenole send -level attention -source myproj "レビューをお願いします"
```

あとは Claude に長い作業を頼んで、別の窓へどうぞ。

### Windows と Linux

`climenole serve` は、アプリなしでも同じ MCP の道具と API を Windows と Linux で提供し、その OS にあるもので知らせます。バナーと光はないので、その level は通知で知らせます。

| | 通知 | 音 | 読み上げ |
|---|---|---|---|
| macOS | 通知センター（osascript） | afplay | say |
| Linux | `notify-send`（error と attention は緊急） | `canberra-gtk-play`、なければ `paplay`（freedesktop のサウンドテーマ） | `spd-say`、なければ `espeak-ng` |
| Windows | トースト通知 | PowerShell（`C:\Windows\Media`） | PowerShell（System.Speech） |

音の名前は macOS のもの（`Glass`、`Ping` など）のままで、それぞれの OS で近い音を鳴らします。`forward.away_minutes` が使われていない時間を判断できるのは macOS だけで、ほかの OS ではいつでも転送します。

Claude Code を WSL の中で、climenole を Windows で動かすときは、WSL から Windows の `127.0.0.1` に届くように、ミラーモードのネットワーク（`.wslconfig` の `networkingMode=mirrored`）にしてください。

### Windows と Linux のアプリ

アプリは Windows と Linux でもビルドできますが、試したのは macOS だけです。以下は、こう動くはずという説明です。

```sh
cd app
go build -ldflags "-H windowsgui" -o climenole-app.exe .   # Windows: WebView2 ランタイムが要ります（Windows 11 には入っています）
go build -o climenole-app .                                # Linux: GTK 4 と WebKitGTK 6.0 が要ります（libgtk-4-dev、libwebkitgtk-6.0-dev）
```

- トレイの風船は青です（テンプレートのアイコンがないため）。TODO の数はツールチップに出ます
- Windows: バナーはマウスのある画面に出し、タスクバーには出しません
- Linux: バナーは主画面に出します。Wayland ではアプリが窓の位置を決められず、手前にも保てないので、バナーと光は通知で代わりに知らせます。GNOME では、AppIndicator の拡張がないとトレイが出ません
- 通知をクリックしても、アプリは前面に出ません（フックがアプリを知らせるのは macOS だけです）

## フックでも知らせる

Claude Code のイベントで確実に知らせたいときは、`~/.claude/settings.json` にフックを足します。

```json
{
  "hooks": {
    "Notification": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "Stop": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "UserPromptSubmit": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "PreToolUse": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "PostToolUse": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "SessionEnd": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }]
  }
}
```

| イベント | level | メッセージ |
|---|---|---|
| `Notification`（許可や入力を待っている） | `attention` | Claude Code のメッセージ |
| `Stop`（応答を終えた） | `success` | Claude finished |
| `SubagentStop` | `info` | A subagent finished |
| `UserPromptSubmit`（返事をした） | — | そのセッションの未確認の通知を確認済みにし、セッションの居場所を知らせる |
| `PostToolUse`（ツールが動いた。権限を許可したあとなど） | — | 同上 |
| `PreToolUse`（ツールが動き始める） | — | ツールが動いていることを知らせる。その間は止まっているとしない |
| `SessionEnd`（セッションが終わった。`/exit`、`/clear`、ターミナルを閉じた） | — | そのセッションの未確認の通知を確認済みにし、セッションを一覧から消す |

MCP の道具とフックを両方使っても、1 つのターンでは 1 回だけ知らせます。Claude が終わった・待っている・失敗したと送ったあと、ターンの終わりの `Stop` フックは履歴に残すだけで知らせません。セッションが待っている間は、`Notification` フックの催促（「Claude is waiting for your input」）を知らせ直さず、別の TODO にもしません。権限の確認はフックにしか知らせられないので、知らせます。フックは、Claude が道具を呼び忘れたときと、Claude には知らせられないときのためのものです。

返事をしてから 30 秒以内に終わったターンも、終わったことを知らせません。まだ画面を見ているはずだからです。その `success` は履歴に残し、セッションは「終わりました」になります。待っている・失敗した・権限の確認は、短いターンでも知らせます。ターンの始まりを知るのに `UserPromptSubmit`（権限を許可したときは `PostToolUse`）が要り、なければこれまでどおり毎回知らせます。30 秒は[設定](#設定)で変えられ、0 にすると毎回知らせます:

```yaml
hooks:
  quiet_turn_seconds: 30
```

Claude が作業中なのに 5 分間何も動かない（ツールが動いていない、通知も返事もない）セッションは、止まっているとして `warning` で 1 回知らせます（「Claude が 5 分動いていません」）。API のエラーで止まったり、固まったりしているかもしれません。Raycast では、また動くまで「Stalled」に出ます。長いビルドと見分けるのに `PreToolUse` が要り、ないセッションは止まっているとしません。5 分は[設定](#設定)で変えられ、0 にすると知らせません:

```yaml
hooks:
  stall_minutes: 5
```

セッションは `source`（セッションを始めたディレクトリ `CLAUDE_PROJECT_DIR` の名前。Claude が途中で `cd` しても別のセッションになりません）と、フックが知らせる Claude Code のセッションの ID で見分けます。同じディレクトリの 2 つのセッションは別のセッションで、片方で返事をしても、消えるのはそのセッションの通知だけです。Claude がツールで送る通知には ID がないので、同じ source のうち最後に動いたセッションのものとし、その source のどのセッションで返事をしても消えます。同じターミナルで新しいセッションが始まると（`/clear`）、前のセッションは終わりです。`UserPromptSubmit` と `PostToolUse` があれば、返事をしたのにバナーが残ったり、スヌーズした通知が鳴り直したりしません。権限の確認を許可しても `UserPromptSubmit` は動かないので、許可待ちの通知を消すには `PostToolUse` も要ります（ツールのたびに動くので、`climenole hook` が 1 回ずつ起動します）。`SessionEnd` があれば、終わったセッションの TODO が、答える人のいないまま残りません。Claude が道具で送ったものも、同じ source のセッションがほかに残っていなければ消えます。kill されたセッションでは `SessionEnd` は動かないので、その TODO は手で済みにしてください（Raycast の ⌘D、または戻れなかったときのトーストから）。

フックはセッションの git のブランチも知らせます。バナー・通知・TODO の窓に「climenole · feat/todo」のように source と並べて出し、source ごとに色を付けます。TODO の窓は source ごとにまとめて並べます。またフックは、セッションが動いているアプリ（ターミナル。`__CFBundleIdentifier` から）も知らせます。climenole はそれを source ごとに覚えておき、バナーや通知センターの通知をクリックすると、そのアプリを前面に出します。Claude が道具で送った通知も同じです。Herdr・Terminal・iTerm2 では、そのセッションのターミナル（タブ）まで戻ります（フックが Herdr の `HC_TERMINAL_ID`、または Claude Code の端末デバイスを知らせます）。Terminal と iTerm2 は、初回に climenole からの操作を許可するか尋ねられます。`UserPromptSubmit` と `PostToolUse` もこれらを知らせるので、アプリを再起動しても、返事をするかツールが動けば、すぐにセッションの居場所が分かります。バナーの × は閉じるだけです。

`climenole hook` は、climenole が動いていなくても失敗せず（終了コード 0）、Claude を止めません。`-level`・`-message`・`-channel` で上書きできます。

### 1Password がコミットの署名を待っているとき

git のコミットを 1Password で署名している（`gpg.ssh.program` が `op-ssh-sign`）と、Claude のコミットが 1Password の承認を待ったまま、気づかずに止まっていることがあります。[`examples/1password-wait.sh`](examples/1password-wait.sh) は、それを知らせる `PreToolUse` のフックです。Claude のコマンドが git を使うとき、裏で見張り、`op-ssh-sign` が 2 秒待っていれば、バナー・音・読み上げ（「Approve the signature in 1Password」）つきの `attention` を送ります。署名が終われば確認済みにします。承認待ち 1 回に 1 件で、1Password がすぐ署名したときは何も知らせません。`jq` が要ります。

```sh
mkdir -p ~/.claude/hooks
curl -fsSL https://raw.githubusercontent.com/ikawaha/climenole/main/examples/1password-wait.sh -o ~/.claude/hooks/1password-wait.sh
```

```json
"PreToolUse": [
  { "matcher": "Bash", "hooks": [{ "type": "command", "command": "sh \"$HOME/.claude/hooks/1password-wait.sh\"", "timeout": 5 }] }
]
```

## CLI

```sh
climenole serve                         # アプリなしで待ち受ける（Windows と Linux でも）
climenole send [-level L] [-title T] [-source S] [-channel C,...] [-sound NAME] MESSAGE
climenole hook                          # フックの入力（stdin）から知らせる・確認済みにする
climenole send -repeat-every 10 -repeat-for 60 -level attention MESSAGE   # 確認されるまで 10 分ごとに
climenole ack ID | -source S            # 通知を確認済みにする（-source でそのセッションの全部）
climenole snooze ID MINUTES             # 通知を何分後かにもう一度知らせる
climenole quiet [1h30m | 90 | off]      # しばらく静かにする・やめる（引数なしで今の状態）
climenole mcp [-add] [-scope user]      # Claude Code への登録コマンド
climenole config [-init]                # 設定を確かめる（-init で例を書き出す）
```

待ち受けるアドレスは `CLIMENOLE_ADDR` で変えられます（ループバックのみ）。

## しくみ

ebira・acron と同じく、API は Goa の DSL で書き、goa-ai で MCP の道具を生成しています。REST と MCP は同じエンドポイントを通ります。

```
design/            Goa + goa-ai の設計（notify サービス、MCP の道具 notify · list_notifications）
gen/               生成コード（手で編集しない）
internal/service   履歴、level ごとの既定、ミュート、重複の抑止
internal/server    REST（/api/notifications）と MCP（/mcp）
internal/config    設定（~/.config/climenole/config.yaml）と状態（~/.local/state/climenole/state.json）の場所、設定の読み込みと監視
internal/present   osascript · afplay · say による提示（アプリなしのとき）
cmd/climenole      CLI
app/               Wails v3 のメニューバーアプリ（バナー、画面の光、通知センター）
```

- **この Mac の中だけ** — ループバックでだけ待ち受け、Host の違うリクエスト（DNS rebinding）と、Origin のついたリクエスト（Web ページから）を断ります
- **通知は手元に** — 履歴はアプリのメモリに 200 件まで。外へは何も送りません

## 開発

```sh
go run goa.design/goa/v3/cmd/goa gen github.com/ikawaha/climenole/design
go test ./...
(cd app && go vet -tags private_mac_apis .)
```

アプリは `private_mac_apis` タグでビルドします（バナーと光の WebView の背景を透明にするため。`app/build.sh` が付けます）。`CLIMENOLE_DEBUG=1` で Wails のデバッグログを出します。

## クレジット

- ロゴとアプリのアイコン: J.-J. グランヴィル（1803–1847）画の挿絵から、*Voyages de Gulliver dans des contrées lointaines*, t. 2, Furne et Cie, Paris, 1838, p. 17。[Internet Archive](https://archive.org/details/voyagesdegullive02swif) の画像から切り出し、紙の色と裏写りを整えました。パブリックドメイン
- 引用: スウィフト『ガリバー旅行記』原民喜 訳（[青空文庫](https://www.aozora.gr.jp/cards/000912/card4673.html)、底本：講談社文芸文庫）

## ライセンス

[AGPL-3.0-only](LICENSE)（それ以降の版は含みません）
