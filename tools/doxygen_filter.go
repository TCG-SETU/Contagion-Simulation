package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	if len(args) == 2 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "expected one Go source file")
		os.Exit(2)
	}

	path := args[0]
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	page := "go_docs_" + strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	fmt.Printf("/**\n\\page %s simulation/%s\n\n", page, filepath.Base(path))

	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			writeDoc(functionName(decl), decl.Doc)
		case *ast.GenDecl:
			if decl.Doc != nil {
				writeDoc(generalDeclName(decl), decl.Doc)
			}
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Doc != nil && spec.Doc != decl.Doc {
						writeDoc(spec.Name.Name, spec.Doc)
					}
				case *ast.ValueSpec:
					if spec.Doc != nil && spec.Doc != decl.Doc {
						names := make([]string, len(spec.Names))
						for i, name := range spec.Names {
							names[i] = name.Name
						}
						writeDoc(strings.Join(names, ", "), spec.Doc)
					}
				}
			}
		}
	}

	fmt.Println("*/")
}

func generalDeclName(decl *ast.GenDecl) string {
	if len(decl.Specs) == 1 {
		switch spec := decl.Specs[0].(type) {
		case *ast.TypeSpec:
			return spec.Name.Name
		case *ast.ValueSpec:
			names := make([]string, len(spec.Names))
			for i, name := range spec.Names {
				names[i] = name.Name
			}
			return strings.Join(names, ", ")
		}
	}
	return decl.Tok.String()
}

func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}

	receiver := function.Recv.List[0].Type
	if pointer, ok := receiver.(*ast.StarExpr); ok {
		receiver = pointer.X
	}
	if ident, ok := receiver.(*ast.Ident); ok {
		return ident.Name + "." + function.Name.Name
	}
	return function.Name.Name
}

func writeDoc(name string, comment *ast.CommentGroup) {
	if comment == nil {
		return
	}
	text := strings.TrimSpace(comment.Text())
	if text == "" {
		return
	}
	fmt.Printf("## `%s`\n\n%s\n\n", name, text)
}
