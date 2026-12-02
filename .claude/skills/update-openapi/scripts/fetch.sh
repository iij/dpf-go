#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# iij/dpf-oapi-docs から swagger.json を取得する。
#
# 使い方: fetch.sh <出力先ディレクトリ> [ref]
#   出力先ディレクトリ  新規作成する（既に存在する場合は中断する）
#   ref               ブランチ・タグ・40 桁のコミット SHA（既定 master）
#
# ref はコミット SHA に解決してから取得する。取得中に上流が更新されても、
# 記録した SHA と中身が食い違わないようにするためである。
#
# 取得した swagger.json に加えて、本リポジトリに置く形の openapi.json を
# 同じディレクトリに作る。中身は上流のままで、末尾に改行が無ければ 1 つ足す
# （既存の openapi.json がこの形であり、差分を内容の変更だけに保つため）。
#
# 標準出力の最終行に "sha=<SHA> version=<info.version>" を出す。
# 終了コード: 0 成功 / 2 取得または検証に失敗
set -euo pipefail

REPO_URL="https://github.com/iij/dpf-oapi-docs"
RAW_BASE="https://raw.githubusercontent.com/iij/dpf-oapi-docs"

out="${1:?出力先ディレクトリを指定してください}"
ref="${2:-master}"

if [ -e "$out" ]; then
	echo "ERROR: $out は既に存在します。新しいディレクトリを指定してください" >&2
	exit 2
fi

if [[ "$ref" =~ ^[0-9a-f]{40}$ ]]; then
	sha="$ref"
else
	# ブランチを優先し、無ければタグ（注釈付きタグは ^{} の行が指す先）を使う
	sha="$(git ls-remote "$REPO_URL" "refs/heads/$ref" | awk '{print $1; exit}')"
	if [ -z "$sha" ]; then
		sha="$(git ls-remote "$REPO_URL" "refs/tags/$ref^{}" "refs/tags/$ref" | awk '{print $1; exit}')"
	fi
fi
if [ -z "${sha:-}" ]; then
	echo "ERROR: ref '$ref' を $REPO_URL で解決できませんでした" >&2
	exit 2
fi
mkdir -p "$out"

if ! curl -fsSL --retry 3 -o "$out/swagger.json" "$RAW_BASE/$sha/swagger.json"; then
	echo "ERROR: swagger.json の取得に失敗しました（sha=$sha）" >&2
	exit 2
fi

# 取得物は信頼できないデータとして扱い、python は -I で起動する。
version="$(python3 -I - "$out/swagger.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    d = json.load(f)
v = str(d.get("openapi", ""))
if not v.startswith("3."):
    sys.exit(f"openapi フィールドが 3.x ではありません: {v!r}")
if not d.get("paths") or not d.get("components", {}).get("schemas"):
    sys.exit("paths または components.schemas がありません")
print(d["info"]["version"])
PY
)" || {
	echo "ERROR: 取得した swagger.json が OpenAPI 3.x として妥当ではありません" >&2
	exit 2
}

cp "$out/swagger.json" "$out/openapi.json"
if [ -n "$(tail -c 1 "$out/openapi.json")" ]; then
	echo >>"$out/openapi.json"
fi

echo "sha=$sha version=$version"
