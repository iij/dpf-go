<!-- SPDX-License-Identifier: Apache-2.0 -->

# Changelog

本ファイルの形式は [Keep a Changelog](https://keepachangelog.com/ja/1.1.0/) に、
バージョン番号は [Semantic Versioning](https://semver.org/lang/ja/) に従います。

> [!NOTE]
> `v1.0.0` に達するまでは、マイナーバージョンの更新に破壊的変更が含まれることがあります。

## [Unreleased]

### Changed

- `openapi.json` を DPF-API 3.7.0 から 3.8.2 へ更新し、クライアントを再生成した
  （iij/dpf-oapi-docs `d0a3035`）。公開 API（型・関数・定数）に変更は無い
  - レコード作成（`RecordsAPI.PostRecord`）の `name` の上限が 255 文字から **250 文字**に
    なった。ゾーン名と末尾のドットを含めた全体の長さである。型は変わらないが、従来は
    受け付けられた 251〜255 文字の名前は API に拒否される。本ライブラリは長さを検査しない
    ため、拒否は API のエラー応答として返る。仕様上、レコードの一括置き換え
    （`RecordsAPI.PutRecord` の `OverwriteRecords`）と取得結果（`Record`）の `name` の
    上限は 255 文字のまま

## [0.6.0] - 2026-09-29

### Changed

- **破壊的変更**: ゾーン単位の排他の状態を、**SOA レコードのラベルからゾーンのラベルへ移した**。
  仕様は `specs/009-zone-label-lock` を参照
  - **排他がゾーンに痕跡を残さなくなった。** ゾーンのラベルは未反映の編集の概念を持たないため、
    取得・延長・解放のいずれもゾーンに未反映の編集を作らず、ゾーン反映を必要としない。
    保持中でも DNSSEC の有効化などゾーン単位の操作が妨げられない
  - **レコードの一括更新とゾーン反映（`PatchZoneAtomicChanges`）が排他に影響しなくなった。**
    置き換えの対象はレコードであり、ゾーンのラベルは別のリソースであるためである。反映の後も
    排他は保持され、通常どおり解放できる。`utils.ZoneApplier.Apply` は反映の後に通常の解放を行う
  - **排他がレコードのラベルを消費しなくなった。** 利用者は SOA レコードのラベルを 10 個すべて
    使える。代わりに**ゾーンのラベルを 1 つ、恒久的に消費する**（解放してもラベルは残る。
    削除すると「一度も取得されていない」状態と区別が付かなくなるため）。利用者がそのゾーンへ
    付けられるラベルは 9 個までになる
  - **保持中に他ユーザや管理画面からレコードを編集することは止められなくなった。** 保持中の
    SOA が編集予定にならないためである。**2 者が同時に取得しないことは従来どおり、一時レコード
    追加ロックの重複の拒否によって機械的に保証される**（この拒否は編集者が誰かに依らないため、
    ユーザをまたいで効く）。`utils` のパッケージ文書の比較表を実態に合わせて改めた
  - **旧版（v0.5.0 以前）と混在させられない。** 新旧が同じゾーンを触ると互いの排他を認識できず、
    両方が取得に成功しうる。ライブラリは検出できないため、**同じゾーンを触るプログラムはまとめて
    更新すること。** 旧版が SOA レコードへ残したラベルと未反映の編集は掃除されない

- **破壊的変更**: `utils.NewMutex` の第 2 引数に `dpf.ZonesApi` が入った。引数を 1 つ足す機械的な
  置き換えで対応できる

  ```go
  // v0.5.0
  mu := utils.NewMutex(client.RecordsAPI, zoneID)
  // 以降
  mu := utils.NewMutex(client.RecordsAPI, client.ZonesAPI, zoneID)
  ```

  `utils.NewZoneApplier` の呼び出し方は変わらない（既にゾーン API を受け取っている）

- **破壊的変更**: `dpf.ZonesApi` に `GetZoneLabels` と `PutZoneLabels` が加わった。自分でこの
  インターフェースを実装している利用者に影響する。`*dpf.ZonesAPIService` は追加後も満たすため、
  `client.ZonesAPI` を渡している利用者への影響は無い
- **破壊的変更**: `utils.ErrLabelLimit` の意味が「**ゾーンの**ラベルの枠が足りない」へ変わった。
  番兵の値は同じであるため `errors.Is` による分岐は壊れない
- `utils.WithOwner` に渡せる保持者を **1 文字以上 32 文字以下**に定めた。超える場合は書き込みを
  試みずに `utils.ErrOwnerTooLong` を返す。**黙って切り詰めることはしない**（切り詰めると別の
  インスタンスと同じ保持者になり、延長と解放の宛先の判別が壊れる）。文字の種類に制約は無い
- 既定の保持者の生成を変えた。構成は従来どおり「ホスト名・PID・乱数」だが、**ホスト名の枠を
  15 文字に固定**し、超える場合は先頭を残して右側を落とす。同じホストであれば常に同じホスト名
  部分になる

### Added

- `utils.ZoneLockLabelKey`: 排他の状態を格納するゾーンのラベルのキー（`lock.dpf-go`）。値は
  保持者と奪ってよい時刻を 1 つに詰めた `<保持者>-<奪ってよい時刻の 10 桁>` である。**読み出しは
  右端から固定幅で行うため、保持者に区切りと同じ文字が含まれていても曖昧にならない**
- `utils.ErrOwnerTooLong`: 保持者が 32 文字を超える場合の番兵。取得を待つ指定があっても待たない
  （待っても解消しない状態であるため）

- `utils.ErrSkipApply`: 編集の結果を反映しないことを表す合図。`utils.ZoneApplier.Apply` の
  編集関数がこれを返すと、一括置き換えを行わずに排他を解放して `nil` を返す。公開されている
  レコードを読んだ結果、変える必要が無かった場合に使う。仕様は `specs/007-zone-atomic-apply`
  （FR-018b）を参照
  - **空の一覧を返すこととは別である。** 空は従来どおり `utils.ErrNoRecords`（失敗）であり、
    ゾーンの全削除と区別できないため成功にはしない
  - 省略しても排他の取得・公開されているレコードの取得・解放は行われる。減るのは一括置き換えと
    反映の待ちであり、**公開されているゾーンのシリアルと履歴が動かない**ことが効果である
  - 省略した場合の排他は通常どおり解放される。すなわち省略は解放の失敗が戻り値に現れる唯一の
    成功経路であり、`ErrSkipApply` を返しても解放に失敗すればそのエラーが返る

## [0.5.0] - 2026-09-25

### Added

- `utils.Locker`: ゾーン単位の排他の抽象。`Lock` / `Renew` / `Unlock` の 3 つだけを求める。
  既定は従来どおり DPF-API のレコードを用いる `utils.Mutex` だが、etcd などの分散ロックを
  実装して差し替えられる。仕様は `specs/008-pluggable-lock` を参照
  - **外部の仕組みを使う排他に替えると、別ユーザや管理画面からの編集を止める効果が失われる。**
    既定のレコードを用いる排他は、編集中のレコードへの他ユーザからの編集を DPF-API が拒否する
    ことによって、本ライブラリを使っていない相手にも効く。2 つの方式の比較は `utils` の
    パッケージ文書を参照
  - **1 つの値は 1 つのゾーンに対する 1 つの保持者を表す。** どのゾーンに対応するかを決める
    責任は実装の側にあり、本パッケージは取り違えを検出できない
- `utils.RunLocked`: 任意の排他を保持したまま処理を実行する。`utils.Mutex.Do` と同じ約束を
  `utils.Locker` に対して提供する。`Mutex.Do` はこの薄い包みとして残る
- `utils.RenewIntervaler`: 延長の間隔を申告する任意のインターフェース。実装しなくてもよい。
  `utils.Mutex` は保持期間の 1/3 を申告する
- `utils.HoldOption` / `utils.WithRenewEvery`（延長の間隔。排他の申告を上書きする）/
  `utils.DefaultRenewInterval`（5 分。排他が申告しない場合に使う）
- `utils.ApplierOption` / `utils.WithLocker`（`ZoneApplier` の排他を差し替える）/
  `utils.WithLockOptions`（既定の排他への設定）/ `utils.WithHoldOptions`（実行への設定）
- `utils/lockertest`: 自作の `utils.Locker` が契約を満たすかを機械的に確かめる `Run` と、
  メモリ内の参照実装 `NewMemory` を提供する。`testing` を `utils` へ持ち込まないために
  別パッケージにしている
  - 再入の禁止、取得を待たないこと、`Renew` での保持の喪失の報告、他者の排他を解放しない
    ことなど、取り違えやすい約束を項目ごとに確かめる

### Changed

- **破壊的変更**: `utils.NewZoneApplier` の可変長引数の型を `utils.Option` から
  `utils.ApplierOption` へ変更した。排他への設定は `utils.WithLockOptions` で包む

  ```go
  // v0.4.0
  utils.NewZoneApplier(cr, cz, cj, zoneID, utils.WithTTL(30*time.Minute))
  // 以降
  utils.NewZoneApplier(cr, cz, cj, zoneID,
      utils.WithLockOptions(utils.WithTTL(30*time.Minute)))
  ```

- **破壊的変更**: `utils.WithLockWait` を `utils.Option`（`NewMutex` に渡す）から
  `utils.HoldOption`（`Do` / `RunLocked` に渡す）へ変更した。待機は排他の性質ではなく
  実行 1 回ごとの判断であるためである。`utils.Mutex.LockWait` は従来どおり使える

  ```go
  // v0.4.0
  mu := utils.NewMutex(cr, zoneID, utils.WithLockWait(5*time.Second))
  err := mu.Do(ctx, fn)
  // 以降
  mu := utils.NewMutex(cr, zoneID)
  err := mu.Do(ctx, fn, utils.WithLockWait(5*time.Second))
  ```

- **破壊的変更**: `utils.ZoneApplier.Owner` を削除した。排他を差し替えられるようになり、
  保持者を表す値を持たない実装がありうるためである。既定の排他の保持者を知りたい場合は、
  `utils.NewMutex` で作った排他を `utils.WithLocker` で渡し、その `Owner` を参照する
- `utils.Mutex.Do` は `utils.RunLocked` の薄い包みになった。呼び出し方と挙動は変わらない
- `utils.WithRenewInterval` は「この排他が申告する延長の間隔」を指定する Option になった。
  `NewMutex` に渡す点も既定（保持期間の 1/3）も変わらない

## [0.4.0] - 2026-09-24

### Added

- `utils.Mutex.Do`: 排他を保持したまま処理を実行する。実行中は保持期間を自動で延長し、
  終了時に解放する。排他を他者に奪われた場合は、処理へ渡した `context` を打ち切って
  `utils.ErrNotLockHolder` を返す。取得と解放の対、および延長を利用者が書く必要がなくなる。
  仕様は `specs/007-zone-atomic-apply` を参照
  - 延長が「保持者でない」以外の理由で失敗した場合は次の周期で再試行する。**失敗が続く間は、
    排他が実際には失効しているのに処理が走りうる。** この窓の長さは延長の間隔に依存する
  - 処理の異常終了（panic）は捕捉しない。この場合、排他は保持期間の経過によって解ける
  - `Do` が復帰した時点で、延長のための goroutine は終了している
- `utils.ZoneApplier` / `utils.NewZoneApplier` / `ZoneApplier.Apply`: ゾーン全体を読んで
  編集し、一括で置き換えて反映する。排他の下で行い、利用者が書くのは編集の内容だけである
  - `overwrite_soa` と `overwrite_zone_apex_ns` は常に `false` で送る。**これらの既定値は
    `true` であり、公開されているレコードから組み立てたリクエストをそのまま送ると SOA と
    Zone Apex の NS が意図せず置き換わる。** 利用者が変更する手段は設けていない
  - 一括置き換えは排他を解く（排他のラベルは SOA の「未反映の編集」としてのみ存在し、
    一括置き換えは未反映の編集を引き継がないため）。このため反映の前に自動延長を止め、
    反映の後は排他が残っていた場合に限り解放する。**成功した呼び出しが解放に起因して
    失敗することはない**
  - 編集関数の入力と出力は同じ型である。編集しない要素はそのまま返せばよく、ラベル・TTL・
    コメントを写し忘れて失う心配がない
- `utils.ZoneRecordsEditor` / `utils.ApplyOption` / `utils.ErrNoRecords`
- `utils.WithRenewInterval`（延長の間隔。既定は保持期間の 1/3）/ `utils.WithLockWait`
  （排他を取得できるまで待つ間隔。既定は待たない）/ `utils.WithApplyDescription`
- `utils.Mutex.Owner` / `utils.ZoneApplier.Owner`: 排他の保持者を表す値を返す（診断用）

### Changed

- **破壊的変更**: `dpf.ZonesApi` に `PatchZoneAtomicChanges` を、`dpf.RecordsApi` に
  `GetRecordCurrents` を追加した。`client.ZonesAPI` / `client.RecordsAPI` を渡している場合は
  影響しない。これらのインターフェースを自分で実装している場合は追随が必要
- `dpf.JobsApi` を新設した（`SyncWaitContext` のみ）。新規のため既存の利用者に影響しない
- `utils.Mutex` の godoc に、ゾーン全体の一括置き換えを排他の保持中に使えないこと、および
  その場合は `utils.ZoneApplier` を使うことを明記した

## [0.3.0] - 2026-09-18

### Added

- `utils.Mutex.Renew`: 保持している排他の奪ってよい時刻を延長する
- `utils.Mutex.Owner`: 排他の保持者を表す値を返す
- `utils.ErrNotLockHolder` / `utils.ErrLabelLimit`
- `utils.WithLockRecordTTL` / `utils.WithVerifyTimeout` /
  `utils.WithLockRecordLabel` / `utils.WithLockRecordContent`
- `utils.DefaultLockRecordTTL`（1 分）/ `utils.DefaultVerifyTimeout`（10 秒）/
  `utils.DefaultLockRecordLabel`（`_dpf-go-lock`）

### Changed

- **破壊的変更**: `utils.Mutex` のゾーン単位ロックを、同一のアクセストークンを用いる
  複数のプログラム間でも排他が成立する方式へ改めた。仕様は
  `specs/006-zone-lock-redesign` を参照
  - `Lock` は再入できなくなった。保持中の再取得は `utils.ErrStillLock` を返す。
    保持期間を延ばす場合は新設の `Renew` を使う
  - 取得の判定は「奪ってよい時刻」のみで行う。owner が自分自身であることは取得の
    条件ではなくなった。奪ってよい時刻が数値として解釈できない場合は、保持者不明として
    取得を許す（以前は誰も取得できなくなった）
  - 既定の owner の形式が「ホスト名の nodename」から「nodename-PID-ランダム値」へ変わり、
    `NewMutex` の呼び出しごとに異なる値になった。`Owner` で取得できる
  - `Unlock` と `Renew` は保持者の確認を伴う。保持者でない場合は他者の排他を変更せず
    `utils.ErrNotLockHolder` を返す
  - 取得の前後で、ゾーンに専用のレコード（既定 `_dpf-go-lock` の TXT）を一時的に
    追加予定の状態で作る。排他が取得できた時点で取り消すため、権威サーバへは公開されない。
    保持中に他者がゾーン反映した場合に公開されうるが、次の取得が削除予定にして
    入れ直すことで自力で回復する
  - 排他は SOA レコードのラベルを 2 つ使う。上限（10 個）を超える場合は
    新設の `utils.ErrLabelLimit` を返し、書き込みを試みない
- **破壊的変更**: `dpf.RecordsApi` に `PostRecord` / `DeleteRecord` /
  `DeleteRecordChanges` を追加した。`client.RecordsAPI` を渡している場合は影響しない。
  このインターフェースを自分で実装している場合は追随が必要

### Fixed

- 同一のアクセストークンを用いる複数のプログラムの間で、ゾーン単位ロックが排他として
  成立していなかった。DPF-API は編集中のレコードへの他ユーザからの編集を拒否するが、
  同一ユーザからの編集は拒否しないため、ラベルの読み取りから書き込みまでの間に競合すると
  両方が取得に成功しうる状態だった
- `Lock` が非同期のレコード更新の完了を待たずに復帰していた。書き込んだ内容が読み出せる
  ことを確認してから復帰する
- SOA レコードの行の選び方を、編集予定（state=3）を優先する形に改めた。編集予定の行と
  反映済み（state=0）の行が同時に返る場合、反映済みを優先するとロックのラベルが付いて
  いない行を読み、保持中の排他を他者へ渡しうる。現行の DPF-API は SOA を 1 行しか
  返さないため実測では発生しないが、応答が変わった場合に備える。一意に決まらない場合は
  エラーを返し、黙って選ばない

## [0.2.0] - 2026-09-18

### Added

- Kubernetes の Secret からトークンを取得する `misc/k8s` モジュール。
  `NewTokenProviderFromEnvironment` は引数なしで使え、クラスタ内で動かす場合は
  資格情報に紐づく名前空間の Secret `dpf-token` の `data.token` を読む。
  名前空間・Secret 名・キー名は `WithNamespace` / `WithSecretName` / `WithKey` で
  変更できる。接続情報を自分で用意する場合は `NewTokenProvider` に `SecretsAPI` を渡す
  - 接続情報は Kubernetes の標準的なクライアントと同じ順序で選ぶ。環境変数
    `KUBECONFIG` が指す設定ファイル（未設定なら `~/.kube/config`）を先に見て、
    そこから接続情報が得られない場合にクラスタ内で割り当てられた資格情報を使う。
    どちらからも得られない場合は `ErrNoCredentials` を返す
  - 名前空間は選ばれた認証情報が持つ値のみを用い、決まらない場合は
    `ErrNamespaceUnknown` を返す。`default` を補わず、別の認証情報の名前空間へ
    回り込むこともしない。この点は client-go の挙動と異なる
  - 他のシークレット管理サービス連携と同様、本体（`github.com/iij/dpf-go`）の
    依存は増えない。`k8s.io/client-go` は `misc/k8s` にのみ現れる
- `misc/vault`、`misc/aws`、`misc/azure`、`misc/gcp` の各モジュールに `LICENSE` を追加。
  Go モジュールの配布単位はモジュールのディレクトリ配下であるため、これらを独立に
  取得した利用者にはリポジトリルートの `LICENSE` が届かなかった
- 変更を `main` へ入れる前の検査をまとめて実行する `make check`。ビルド、単体テスト、
  整形・静的解析、ファイル冒頭の規約、依存ライセンス、到達可能な既知脆弱性、
  シークレットの混入を実行する。1 つが失敗しても残りを実行して最後にまとめて報告する
- ファイル冒頭の規約を検査する `make check-headers`。すべての Go ファイル（テスト・
  生成物を含む）の先頭行の SPDX 識別子と、`package` 宣言より前の `nolint`
  （ファイル全体に効く）を検出する
- 依存ライセンスを許容リストと照合する `make check-licenses`。判定の対象は実際に
  import されるパッケージで、許容リストは `licenses-allowlist.txt` に定義する。
  ソース提供義務を伴うライセンス（MPL-2.0）が本体モジュールに現れた場合は失敗する
- 到達可能な既知脆弱性を検査する `make check-vuln`
- リリース公開時に SBOM (`sbom.spdx.json`, SPDX 2.3) を生成し、リリースアセットとして添付する。
  root と `misc/*` の計 6 モジュールの依存を単一の文書に含む
- SBOM に対する SLSA provenance attestation。生成元のワークフローとタグを
  `gh attestation verify` で検証できる（public リポジトリでのみ有効）

### Changed

- リポジトリ内の全 6 モジュールの依存を最新版へ更新。主なものは
  `miekg/dns` v1.1.73、OpenTelemetry v1.46.0、`aws-sdk-go-v2` v1.47.0、
  `azcore` v1.23.1、`google.golang.org/api` v0.298.0、`go-jose/v4` v4.1.5。
  `k8s.io/client-go` は最新の安定版である v0.37.0 を維持している
- `make lint` を `make check-lint` に改名。設定を `.golangci.yml` に固定し、
  整形の検査も同ターゲットが担うようにした。検査は作業ツリーを書き換えない
  （書き換えるのは `make fmt`）
- ビルド・テスト・各検査の対象モジュールを `go.mod` の位置から導出するようにした。
  固定の列挙を持たないため、モジュールを増やしても対象から漏れない
- 検査ツール（`golangci-lint`、`go-licenses`、`govulncheck`、`betterleaks`）の版を
  `Makefile` で固定。CI は自前で版を持たず、同じ値を参照する。導入済みの版が異なる場合、
  検査は省略されず中断する
- シークレットの混入検査を `gitleaks` から
  [`betterleaks`](https://github.com/betterleaks/betterleaks) v1.8.1 へ移行。
  三段構え（`pre-commit` / `pre-push` / CI）の構成と検査対象は変わらない。
  `make gitleaks` は `make betterleaks` に、設定ファイルは `.gitleaks.toml` /
  `.gitleaksignore` から `.betterleaks.toml` / `.betterleaksignore` に、
  CI のワークフローは `gitleaks` から `betterleaks` に改名した

### Fixed

- `internal/integration` の 8 ファイルに欠けていた `// SPDX-License-Identifier: Apache-2.0` を付与
- `misc/gcp` の `google.golang.org/grpc` を v1.82.0 から v1.84.0 へ更新
  （GO-2026-6061、GO-2026-6348）
- `misc/vault` の `github.com/go-jose/go-jose/v4` を v4.1.1 から v4.1.5 へ更新（GO-2026-4945）

## [0.1.0] - 2026-08-28

初回リリース。

### Added

#### API クライアント（`github.com/iij/dpf-go`）

- DPF-API 3.7.0 に対応した API クライアント。`openapi.json` から OpenAPI Generator で生成
- 一覧 API の全ページを取得する `ExecuteAll()`。16 個の API に生成され、1 ページあたりの取得件数は通常の一覧 API が 10000 件、log 系 API が 100 件
- 非同期ジョブの完了を待つ `JobsAPIService.SyncWait()`
- OpenTelemetry によるトレース。API リクエストごとにクライアントスパンを生成し、トレースコンテキストを伝播する（計装スコープ名 `github.com/iij/dpf-go`）

#### ユーティリティ（`github.com/iij/dpf-go/utils`）

- `Client` — レート制限（既定 5 req/s、バースト 10）、最大同時実行数（既定 5）、リトライ（既定 3 回）、タイムアウト（既定 30 秒）、User-Agent を備えたクライアントラッパー。制限は HTTP Transport 層で適用されるため、`GetAPIClient()` 経由の直接リクエストにも効く
- トークン管理 — `TokenProvider` を API リクエストのたびに評価し、外部でローテーションされたトークンをクライアント再生成なしで反映する。`TokenFromString` / `TokenFromFile` / `TokenFromEnv`、`WithTokenTTL` によるキャッシュ、`TokenError` / `ErrTokenRequired`。別ホストへのリダイレクト時にはトークンを付与しない
- ゾーン取得 — `GetZoneFromName`（longest match）、`GetZoneIDFromZonename`、`GetZoneFromZonename`、`GetZoneFromServiceCode`、`GetZoneIdFromServiceCode`。名前の比較は miekg/dns で正規化して行う
- レコード取得 — `GetRecordFromRecordName`、`GetRecordFromZonename`、`GetRecordFromZoneID`
- `Mutex` — SOA レコードのラベルを用いたゾーン単位のロック（既定 TTL 15 分）。`Lock` / `Unlock` / `LockWait`、`ErrStillLock`
- `GetJobID` — レスポンスから `request_id` を取得

#### シークレット管理サービス連携

本体に依存しない独立モジュールとして提供する。`NewTokenProvider` が返す関数は `utils.WithTokenProvider` にそのまま渡せる。

- `github.com/iij/dpf-go/misc/vault` — HashiCorp Vault (KV v1/v2)
- `github.com/iij/dpf-go/misc/aws` — AWS Secrets Manager
- `github.com/iij/dpf-go/misc/azure` — Azure Key Vault
- `github.com/iij/dpf-go/misc/gcp` — Google Secret Manager

#### その他

- Apache License 2.0 のもとで公開。全ファイルに SPDX ライセンス識別子を付与
- セキュリティポリシー（[`.github/SECURITY.md`](.github/SECURITY.md)）

[Unreleased]: https://github.com/iij/dpf-go/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/iij/dpf-go/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/iij/dpf-go/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/iij/dpf-go/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/iij/dpf-go/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/iij/dpf-go/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/iij/dpf-go/releases/tag/v0.1.0
