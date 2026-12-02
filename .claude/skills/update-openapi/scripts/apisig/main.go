// SPDX-License-Identifier: Apache-2.0

// apisig は Go パッケージの公開 API を 1 シンボル 1 行で書き出し、
// 2 つの書き出しを比べて互換性を壊す変更を報告する。
//
// openapi.json の更新で再生成した結果、既存の構造体・インターフェース・関数・
// 定数が変わっていないかを確かめるためのもの。標準ライブラリだけで動き、
// 外部ツールを取得しない。
//
// 使い方:
//
//	go run ./.claude/skills/update-openapi/scripts/apisig dump <パッケージのディレクトリ> > before.sig
//	go run ./.claude/skills/update-openapi/scripts/apisig compare before.sig after.sig
//
// compare の終了コード: 0 互換性を壊す変更なし / 1 あり / 2 実行できなかった
//
// 1 行は "種別 名前<TAB>詳細" の形をとる。名前が同じで詳細が違えば「変更」、
// 前にしか無ければ「削除」、後にしか無ければ「追加」と判定する。
// 変更と削除はすべて互換性を壊す扱いとする。追加は原則として壊さないが、
// インターフェースへのメソッド追加は自前の実装を壊すため壊す扱いとする。
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "dump":
		if len(os.Args) != 3 {
			usage()
		}
		lines, err := dump(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
			os.Exit(2)
		}
		w := bufio.NewWriter(os.Stdout)
		for _, l := range lines {
			fmt.Fprintln(w, l)
		}
		if err := w.Flush(); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
			os.Exit(2)
		}
	case "compare":
		if len(os.Args) != 4 {
			usage()
		}
		os.Exit(compare(os.Args[2], os.Args[3]))
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: apisig dump <dir> | apisig compare <before> <after>")
	os.Exit(2)
}

// dump はディレクトリのパッケージの公開 API を整列済みの行で返す。
// 対象ファイルは go/build の既定の条件（ビルドタグ・_test.go 除外）で選ぶ。
func dump(dir string) ([]string, error) {
	bp, err := build.Default.ImportDir(dir, 0)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var out []string
	add := func(kind, name, detail string) {
		out = append(out, kind+" "+name+"\t"+detail)
	}
	for _, name := range bp.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				sig := render(fset, &ast.FuncType{Params: d.Type.Params, Results: d.Type.Results})
				sig = strings.TrimPrefix(sig, "func")
				if d.Recv == nil {
					add("func", d.Name.Name, sig)
					continue
				}
				recv := render(fset, d.Recv.List[0].Type)
				if !ast.IsExported(strings.TrimLeft(recvBase(recv), "*")) {
					continue
				}
				add("method", "("+recv+")."+d.Name.Name, sig)
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() {
							typeSpec(fset, s, add)
						}
					case *ast.ValueSpec:
						for i, n := range s.Names {
							if !n.IsExported() {
								continue
							}
							detail := ""
							if s.Type != nil {
								detail = render(fset, s.Type)
							}
							// 定数の値は列挙値そのものであり、変われば利用者の比較が壊れる
							if d.Tok == token.CONST && i < len(s.Values) {
								detail += " = " + render(fset, s.Values[i])
							}
							add(strings.ToLower(d.Tok.String()), n.Name, detail)
						}
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// recvBase は "*Foo[T]" のような受け手型から型名部分を取り出す。
func recvBase(recv string) string {
	if i := strings.IndexByte(recv, '['); i >= 0 {
		return recv[:i]
	}
	return recv
}

func typeSpec(fset *token.FileSet, s *ast.TypeSpec, add func(kind, name, detail string)) {
	name := s.Name.Name
	if s.Assign.IsValid() {
		add("type", name, "= "+render(fset, s.Type))
		return
	}
	switch t := s.Type.(type) {
	case *ast.StructType:
		add("type", name, "struct")
		for _, f := range t.Fields.List {
			ft := render(fset, f.Type)
			if f.Tag != nil {
				ft += " " + f.Tag.Value
			}
			if len(f.Names) == 0 {
				add("embed", name+"."+strings.TrimLeft(ft, "*"), ft)
				continue
			}
			for _, n := range f.Names {
				if n.IsExported() {
					add("field", name+"."+n.Name, ft)
				}
			}
		}
	case *ast.InterfaceType:
		add("type", name, "interface")
		for _, m := range t.Methods.List {
			if len(m.Names) == 0 {
				add("ifaceembed", name+"."+render(fset, m.Type), "")
				continue
			}
			for _, n := range m.Names {
				sig := strings.TrimPrefix(render(fset, m.Type), "func")
				add("ifacemethod", name+"."+n.Name, sig)
			}
		}
	default:
		add("type", name, render(fset, s.Type))
	}
}

// render は式を 1 行の文字列にする。複数行にわたる値は空白を詰める。
func render(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n); err != nil {
		return "<render error: " + err.Error() + ">"
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func load(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if l == "" {
			continue
		}
		k, v, _ := strings.Cut(l, "\t")
		m[k] = v
	}
	return m, nil
}

func compare(beforePath, afterPath string) int {
	before, err := load(beforePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		return 2
	}
	after, err := load(afterPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		return 2
	}

	var removed, changed, addedBreaking, added []string
	for k, bv := range before {
		av, ok := after[k]
		switch {
		case !ok:
			removed = append(removed, fmt.Sprintf("  - %s  %s", k, bv))
		case av != bv:
			changed = append(changed, fmt.Sprintf("  ~ %s\n      前: %s\n      後: %s", k, bv, av))
		}
	}
	for k, av := range after {
		if _, ok := before[k]; ok {
			continue
		}
		line := fmt.Sprintf("  + %s  %s", k, av)
		// 既存インターフェースへのメソッド追加は、自前で実装している利用者を壊す
		if strings.HasPrefix(k, "ifacemethod ") || strings.HasPrefix(k, "ifaceembed ") {
			iface := strings.SplitN(strings.Fields(k)[1], ".", 2)[0]
			if _, existed := before["type "+iface]; existed {
				addedBreaking = append(addedBreaking, line)
				continue
			}
		}
		added = append(added, line)
	}
	for _, s := range [][]string{removed, changed, addedBreaking, added} {
		sort.Strings(s)
	}

	section := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Printf("%s（%d 件）\n", title, len(items))
		for _, it := range items {
			fmt.Println(it)
		}
		fmt.Println()
	}
	section("[破壊的] 削除された公開シンボル", removed)
	section("[破壊的] 型・シグネチャ・値が変わった公開シンボル", changed)
	section("[破壊的] 既存インターフェースへのメソッド追加", addedBreaking)
	section("[互換] 追加された公開シンボル", added)

	nb := len(removed) + len(changed) + len(addedBreaking)
	fmt.Printf("SUMMARY: breaking=%d added=%d\n", nb, len(added))
	if nb > 0 {
		return 1
	}
	return 0
}
