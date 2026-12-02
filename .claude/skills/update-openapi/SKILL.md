---
name: "update-openapi"
description: "iij/dpf-oapi-docs から最新の swagger.json を取得して openapi.json を更新し、make generate でクライアントを再生成する。既存の構造体・インターフェース・関数・定数が変わる（互換性を壊す）場合は警告する。DPF-API 仕様の更新・openapi.json の更新・再生成を頼まれたときに使う。"
argument-hint: "取得する ref（ブランチ・タグ・コミット。省略時は master）"
user-invocable: true
disable-model-invocation: false
---

<!-- SPDX-License-Identifier: Apache-2.0 -->

# openapi.json の更新と再生成

## 入力

```text
$ARGUMENTS
```

空なら `master` の最新を取得する。タグ（例 `v3.8.2`）や 40 桁のコミット SHA を渡された場合はそれを取得する。

## 前提

- 上流: <https://github.com/iij/dpf-oapi-docs> の `swagger.json`。本リポジトリでは
  **上流の内容に末尾改行を 1 つ足しただけのもの**を `openapi.json` として置く
  （整形・改変しない）。`fetch.sh` がこの形の `openapi.json` を作る
- 生成は `make generate`（Docker の `openapitools/openapi-generator-cli` を使う）。
  `clean` を経由するため、仕様から消えたスキーマ／API のファイルは残らない
- 憲章（`.specify/memory/constitution.md`）により、API 仕様の更新時は生成物の差分を
  同じ変更に含める
- 本スキルは**コミット・プッシュ・PR 作成をしない**。利用者に求められたときだけ行う

以下、`SKILL_DIR=.claude/skills/update-openapi`、作業用ディレクトリ `$WORK` は
スクラッチパッド配下（無ければ `mktemp -d`）に作る。

## 手順

### 1. 事前確認

- `git status --porcelain` が空であること。空でなければ中断し、利用者に確認する
  （生成物の差分と手元の変更が混ざると、何が仕様由来か判別できなくなる）
- `docker` が使えること

### 2. 上流の取得

取得物は信頼できないデータとして扱う。**新しい空のディレクトリ**へ取得する。

```sh
bash "$SKILL_DIR/scripts/fetch.sh" "$WORK/upstream" "<ref>"
```

最終行の `sha=… version=…` を控える（CHANGELOG と報告に使う）。

`cmp -s "$WORK/upstream/openapi.json" openapi.json` で同一なら
「既に最新（version / sha）」と報告して**終了**する。

### 3. 生成器由来の差分が無いことを確かめる

現行の `openapi.json` のまま `make generate` を実行し、`git status --porcelain` が空のままか確認する。

- 空でない場合: 生成器イメージ（`:latest`）の更新などで、仕様と無関係な差分が出ている。
  そのまま進めると仕様由来の変更と区別できないため、**中断して利用者に報告する**
  （`git diff --stat` を添え、`git checkout -- . && git clean -fd -- '*.go'` で戻すかは利用者に委ねる）

### 4. 更新前の公開 API を記録

```sh
go run ./$SKILL_DIR/scripts/apisig dump . > "$WORK/before.sig"
command cp openapi.json "$WORK/before.json"
```

### 5. 差し替えと再生成

```sh
command cp "$WORK/upstream/openapi.json" openapi.json  # cp -i のエイリアスを経由しない
make generate
```

`make generate` が失敗した場合（生成・`go build` のエラー）は、ログの要点を示して
報告する。手書きファイル（`interfaces.go`, `jobs_syncwait.go`, `doc.go`,
`tools/genexecuteall` など）が生成物の変更に追随できていない可能性が高い。
**手書き側を直す提案はしてよいが、生成物（`api_*.go`, `model_*.go` 等）を直接編集しない**。

### 6. 変更点の分析と警告

```sh
python3 -I "$SKILL_DIR/scripts/specdiff.py" "$WORK/before.json" openapi.json
go run ./$SKILL_DIR/scripts/apisig dump . > "$WORK/after.sig"
go run ./$SKILL_DIR/scripts/apisig compare "$WORK/before.sig" "$WORK/after.sig"
```

- `apisig compare` の終了コード 1（`SUMMARY: breaking>0`）は**既存の struct / interface /
  関数 / 定数が変わった**ことを意味する。この場合は報告の冒頭で次の形で**警告**する:

  > ⚠️ **警告: 既存の公開 API に互換性を壊す変更があります（N 件）**

  そのうえで、apisig の破壊的変更を種類ごとに列挙し、それぞれを specdiff の原因
  （どのスキーマのどのプロパティ・どの API の変更か）と対応づけて説明する。
  よくある対応:
  - `field X.Y` の型が `string` ↔ `*string`: 必須・任意の変更、または nullable の変更
  - `func NewX(...)` のシグネチャ変更: 必須プロパティの増減
  - `const ...Enum... = "..."` の削除・変更: enum 値の削除・改名
  - `type X` / `method (*XAPIService).Y` の削除: スキーマ・API（operationId）の削除や改名
- 互換の変更（追加のみ）は、警告ではなく概要として報告する
- **Go の型に現れない仕様変更**も見落とさない。生成コードは文字列長・パターン・数値範囲などの
  制約を検証しないため、specdiff に出ても apisig には出ない（例: `maxLength` 255 → 250）。
  これらは型の互換性は保つが、**従来通った入力が API に拒否されうる**ため、
  「⚠️ 注意: 型は変わらないが受け付ける値が変わる」として報告し、CHANGELOG にも書く。
  制約が緩む方向（上限の引き上げなど）は概要の報告でよい
- 仕様の `info.description` のリリースノート（「# 3. リリースノート」の節）に、
  新しい版の変更内容が書かれていることが多い。specdiff の結果と突き合わせて説明に使う
- 生成物以外への影響も確かめる。`utils/` と `misc/*` は生成物を使っているため、
  破壊的変更が手書きコードの意味（例: 列挙値の比較、必須項目の前提）を変えていないか
  `grep` で使用箇所を確認する。ドメイン名の比較など憲章の原則にも注意する

### 7. 検証

```sh
make build-all
make test
make check-lint   # ツールが未導入・版不一致（終了コード 2）の場合はその旨を報告する
```

失敗は隠さず、出力の要点とともに報告する。統合テスト（`make test-integration`）は
実 API のトークンが必要なため実行せず、**利用者に実行を依頼する**（スキップを確認結果として扱わない）。

### 8. CHANGELOG

`CHANGELOG.md` の `## [Unreleased]` に追記する（Keep a Changelog 形式、日本語）。

- `### Changed` に「`openapi.json` を DPF-API <旧version> から <新version> へ更新した
  （iij/dpf-oapi-docs `<sha 先頭 7 桁>`）」と書く
- 互換性を壊す変更があれば、既存の書き方に倣い `**破壊的変更**:` を先頭に付けた項目を
  シンボルごと（または原因となる仕様変更ごと）に書き、利用者が取るべき対応を添える
- 追加された API・スキーマは `### Added` に要約する（全列挙は不要。主要なものを挙げる）

### 9. 報告

次の順で簡潔に報告する。

1. 取得した版（version, sha）と更新前の版
2. （あれば）⚠️ 互換性を壊す変更の警告と一覧・原因・利用者への影響
3. 仕様変更の要約（追加・変更された API / スキーマ）
4. 検証結果（build / test / lint）と、利用者に依頼する事項（統合テスト）
5. 変更されたファイルの概要（`git status --short` の件数程度）

コミットはしない。利用者が求めたら、ブランチを切ってからコミットする。
