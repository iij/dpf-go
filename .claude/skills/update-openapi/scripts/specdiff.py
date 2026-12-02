# SPDX-License-Identifier: Apache-2.0
"""2 つの OpenAPI 3.x 文書を比べ、スキーマと API の変更を要約する。

使い方: python3 -I specdiff.py <before.json> <after.json>

生成コードの差分（apisig）は「何が壊れたか」を示すが、「仕様のどこが
変わったからか」は示さない。本スクリプトはその原因側を示す。
説明文（description / example 等）だけの変更は数に入れない。
"""

import json
import sys

METHODS = ("get", "put", "post", "delete", "options", "head", "patch", "trace")
# 生成コードに影響しない注釈的なキー
DOC_KEYS = {"description", "summary", "example", "examples", "title", "x-codegen-request-body-name", "externalDocs", "tags"}


def strip_docs(v):
    if isinstance(v, dict):
        return {k: strip_docs(x) for k, x in v.items() if k not in DOC_KEYS}
    if isinstance(v, list):
        return [strip_docs(x) for x in v]
    return v


def brief(s):
    """スキーマを 1 行で表す（$ref / type / format / enum / nullable）。"""
    if not isinstance(s, dict):
        return repr(s)
    if "$ref" in s:
        return s["$ref"].rsplit("/", 1)[-1]
    parts = []
    for comb in ("allOf", "oneOf", "anyOf"):
        if comb in s:
            parts.append(comb + "[" + ", ".join(brief(x) for x in s[comb]) + "]")
    t = s.get("type")
    if t == "array":
        parts.append("array<" + brief(s.get("items", {})) + ">")
    elif t:
        parts.append(t + (":" + s["format"] if "format" in s else ""))
    if "enum" in s:
        parts.append("enum" + json.dumps(s["enum"], ensure_ascii=False))
    if s.get("nullable"):
        parts.append("nullable")
    return " ".join(parts) or "{}"


CONSTRAINTS = ("minLength", "maxLength", "pattern", "minimum", "maximum", "exclusiveMinimum",
               "exclusiveMaximum", "minItems", "maxItems", "uniqueItems", "default")


def detail(s, schemas):
    """brief に加え、$ref の参照先を 1 段解決して制約（長さ・範囲など）も示す。

    $ref の付け替えだけを見ると、参照先の制約が変わったこと（例: maxLength
    255 → 250）が分からないため。
    """
    t = s
    if isinstance(s, dict) and "$ref" in s:
        t = schemas.get(s["$ref"].rsplit("/", 1)[-1], {})
    if not isinstance(t, dict):
        return brief(s)
    cons = [f"{k}={json.dumps(t[k], ensure_ascii=False)}" for k in CONSTRAINTS if k in t]
    base = brief(s) if "$ref" not in s else f"{brief(s)}={brief(t)}"
    return base + (" [" + ", ".join(cons) + "]" if cons else "")


def diff_schema(name, a, b, out, sa, sb):
    a, b = strip_docs(a), strip_docs(b)
    if a == b:
        return
    lines = []
    pa, pb = a.get("properties", {}), b.get("properties", {})
    for p in sorted(pa.keys() - pb.keys()):
        lines.append(f"    - プロパティ削除: {p} ({detail(pa[p], sa)})")
    for p in sorted(pb.keys() - pa.keys()):
        lines.append(f"    + プロパティ追加: {p} ({detail(pb[p], sb)})")
    for p in sorted(pa.keys() & pb.keys()):
        if pa[p] != pb[p]:
            ba, bb = detail(pa[p], sa), detail(pb[p], sb)
            change = f"{ba} → {bb}" if ba != bb else "制約などの変更"
            lines.append(f"    ~ プロパティ変更: {p}: {change}")
    ra, rb = set(a.get("required", [])), set(b.get("required", []))
    for p in sorted(rb - ra):
        lines.append(f"    ! 必須化: {p}")
    for p in sorted(ra - rb):
        lines.append(f"    ! 任意化: {p}")
    rest_a = {k: v for k, v in a.items() if k not in ("properties", "required")}
    rest_b = {k: v for k, v in b.items() if k not in ("properties", "required")}
    if rest_a != rest_b:
        lines.append(f"    ~ スキーマ自体: {detail(rest_a, sa)} → {detail(rest_b, sb)}")
    out.append(f"  ~ {name}")
    out.extend(lines or ["    ~ その他の変更"])


def operations(doc):
    ops = {}
    for path, item in doc.get("paths", {}).items():
        for m in METHODS:
            if m in item:
                op = dict(item[m])
                op["parameters"] = item.get("parameters", []) + op.get("parameters", [])
                ops[f"{m.upper()} {path}"] = op
    return ops


def diff_operation(key, a, b, out):
    a, b = strip_docs(a), strip_docs(b)
    if a == b:
        return
    lines = []
    if a.get("operationId") != b.get("operationId"):
        lines.append(f"    ! operationId: {a.get('operationId')} → {b.get('operationId')}（Go のメソッド名が変わる）")

    def params(o):
        return {(p.get("in"), p.get("name")): p for p in o.get("parameters", []) if "name" in p}

    qa, qb = params(a), params(b)
    for k in sorted(qa.keys() - qb.keys(), key=str):
        lines.append(f"    - パラメータ削除: {k[0]}:{k[1]}")
    for k in sorted(qb.keys() - qa.keys(), key=str):
        req = "（必須）" if qb[k].get("required") else ""
        lines.append(f"    + パラメータ追加: {k[0]}:{k[1]}{req}")
    for k in sorted(qa.keys() & qb.keys(), key=str):
        if qa[k] != qb[k]:
            lines.append(f"    ~ パラメータ変更: {k[0]}:{k[1]}")
    if a.get("requestBody") != b.get("requestBody"):
        lines.append("    ~ リクエストボディ変更")
    ra, rb = a.get("responses", {}), b.get("responses", {})
    for code in sorted(ra.keys() | rb.keys()):
        if ra.get(code) != rb.get(code):
            what = "追加" if code not in ra else "削除" if code not in rb else "変更"
            lines.append(f"    ~ レスポンス {code} {what}")
    if a.get("security") != b.get("security"):
        lines.append("    ~ security 変更")
    out.append(f"  ~ {key} ({b.get('operationId')})")
    out.extend(lines or ["    ~ その他の変更"])


def main():
    if len(sys.argv) != 3:
        sys.exit("usage: specdiff.py <before.json> <after.json>")
    with open(sys.argv[1], encoding="utf-8") as f:
        old = json.load(f)
    with open(sys.argv[2], encoding="utf-8") as f:
        new = json.load(f)

    print(f"info.version: {old['info'].get('version')} → {new['info'].get('version')}")
    print()

    oa, ob = operations(old), operations(new)
    ops = []
    for k in sorted(oa.keys() - ob.keys()):
        ops.append(f"  - {k} ({oa[k].get('operationId')})")
    for k in sorted(ob.keys() - oa.keys()):
        ops.append(f"  + {k} ({ob[k].get('operationId')})")
    for k in sorted(oa.keys() & ob.keys()):
        diff_operation(k, oa[k], ob[k], ops)
    print("## API (paths)")
    print("\n".join(ops) if ops else "  変更なし")
    print()

    sa = old.get("components", {}).get("schemas", {})
    sb = new.get("components", {}).get("schemas", {})
    sch = []
    for k in sorted(sa.keys() - sb.keys()):
        sch.append(f"  - {k}")
    for k in sorted(sb.keys() - sa.keys()):
        sch.append(f"  + {k} ({detail(sb[k], sb)})")
    for k in sorted(sa.keys() & sb.keys()):
        diff_schema(k, sa[k], sb[k], sch, sa, sb)
    print("## スキーマ (components.schemas)")
    print("\n".join(sch) if sch else "  変更なし")
    print()

    other = []
    for sect in ("parameters", "responses", "requestBodies", "securitySchemes"):
        a = strip_docs(old.get("components", {}).get(sect, {}))
        b = strip_docs(new.get("components", {}).get(sect, {}))
        for k in sorted(a.keys() | b.keys()):
            if a.get(k) != b.get(k):
                what = "追加" if k not in a else "削除" if k not in b else "変更"
                other.append(f"  ~ components.{sect}.{k} {what}")
    if old.get("servers") != new.get("servers"):
        other.append("  ~ servers 変更")
    print("## その他")
    print("\n".join(other) if other else "  変更なし")


if __name__ == "__main__":
    main()
