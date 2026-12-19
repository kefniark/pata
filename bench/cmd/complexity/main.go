// Command complexity measures decoder control flow from the module root.
// Use extra arguments to measure individual Go files in another decoder.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
)

func main() {
	files := os.Args[1:]
	if len(files) == 0 {
		files = []string{"decoder.go", "entropy.go", "tiles.go", "tables.go"}
	}
	fmt.Println("file,functions,if,loops,cases,logical,decisions,body_tokens,validation_calls")
	for _, path := range files {
		src, e := os.ReadFile(path)
		if e != nil {
			panic(e)
		}
		fs := token.NewFileSet()
		f, e := parser.ParseFile(fs, path, src, 0)
		if e != nil {
			panic(e)
		}
		var functions, ifs, loops, cases, logical, tokens, checks int
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			functions++
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.CallExpr:
					if name, ok := v.Fun.(*ast.Ident); ok && name.Name == "require" {
						checks++
					}
				case *ast.IfStmt:
					ifs++
				case *ast.ForStmt, *ast.RangeStmt:
					loops++
				case *ast.CaseClause:
					if v.List != nil {
						cases++
					}
				case *ast.CommClause:
					if v.Comm != nil {
						cases++
					}
				case *ast.BinaryExpr:
					if v.Op == token.LAND || v.Op == token.LOR {
						logical++
					}
				}
				return true
			})
			body := src[fs.Position(fn.Body.Pos()).Offset:fs.Position(fn.Body.End()).Offset]
			var s scanner.Scanner
			s.Init(token.NewFileSet().AddFile("", -1, len(body)), body, nil, 0)
			for {
				_, tok, lit := s.Scan()
				if tok == token.EOF {
					break
				}
				if tok != token.SEMICOLON || lit != "\n" {
					tokens++
				}
			}
		}
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d\n", path, functions, ifs, loops, cases, logical, ifs+loops+cases+logical, tokens, checks)
	}
}
