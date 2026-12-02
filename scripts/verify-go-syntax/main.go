// Command verify-go-syntax checks that every translated Rust example is
// syntactically valid Go. Documentation snippets may be declarations or
// function bodies, so the checker parses them in the smallest valid context.
package main

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
)

type catalog struct {
	Pages []struct {
		Slug   string `json:"slug"`
		Blocks []struct {
			Index          int    `json:"index"`
			SourceLanguage string `json:"sourceLanguage"`
			Code           string `json:"code"`
		} `json:"blocks"`
	} `json:"pages"`
}

var (
	packageLine = regexp.MustCompile(`(?m)^package\s+\w+`)
	importBlock = regexp.MustCompile(`(?ms)^import\s*\((.*?)^\)`)
	importLine  = regexp.MustCompile(`(?m)^import\s+(?:_\s+)?(?:"(?:[^"\\]|\\.)*"|\(?)`)
	declaration = regexp.MustCompile(`(?m)^(?:func\s|type\s|var\s|const\s)`)
)

func parseSource(code string) string {
	code = strings.TrimSpace(code)
	if packageLine.MatchString(code) {
		return code
	}

	body := importBlock.ReplaceAllString(code, "")
	body = importLine.ReplaceAllString(body, "")
	if declaration.MatchString(body) {
		return "package docs\n\n" + body
	}
	return "package docs\n\nfunc example() {\n" + body + "\n}"
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: %s docs/examples.go.json\n", os.Args[0])
		os.Exit(2)
	}

	file, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer file.Close()

	var examples catalog
	if err := json.NewDecoder(file).Decode(&examples); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	checked := 0
	failed := 0
	for _, page := range examples.Pages {
		for _, block := range page.Blocks {
			if block.SourceLanguage != "rust" {
				continue
			}
			checked++
			files := token.NewFileSet()
			if _, err := parser.ParseFile(files, "example.go", parseSource(block.Code), parser.AllErrors); err != nil {
				failed++
				fmt.Printf("%s:%d: invalid Go syntax: %v\n", page.Slug, block.Index, err)
			}
		}
	}

	fmt.Printf("Parsed %d translated Go examples; invalid: %d\n", checked, failed)
	if failed != 0 {
		os.Exit(1)
	}
}
