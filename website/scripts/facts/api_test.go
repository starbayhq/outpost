// Reads the fields of every JSON report and the public Go API.
// scripts/facts.mjs runs it next to facts_test.go in a scratch copy of the pinned source.
package cli

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/build"
	"go/doc"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/resources"
)

type jsonField struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Optional bool   `json:"optional,omitempty"`
}

// The names a struct has on the wire, with embedded structs in place.
func jsonFields(t reflect.Type) []jsonField {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var fields []jsonField
	for n := range t.NumField() {
		f := t.Field(n)
		tag, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		if tag == "-" || !f.IsExported() && !f.Anonymous {
			continue
		}
		if f.Anonymous && tag == "" {
			fields = append(fields, jsonFields(f.Type)...)
			continue
		}
		if tag == "" {
			tag = f.Name
		}
		kind := f.Type
		if kind.Kind() == reflect.Pointer {
			kind = kind.Elem()
		}
		name := map[reflect.Kind]string{
			reflect.String: "string", reflect.Bool: "boolean", reflect.Slice: "array", reflect.Map: "object", reflect.Struct: "object",
			reflect.Int: "number", reflect.Int64: "number", reflect.Uint64: "number", reflect.Float64: "number",
		}[kind.Kind()]
		if name == "" {
			name = kind.String()
		}
		fields = append(fields, jsonField{tag, name, strings.Contains(options, "omit")})
	}
	return fields
}

type apiItem struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Decl string `json:"decl"`
	Doc  string `json:"doc"`
}

func apiItems(t *testing.T, folder, path string) []apiItem {
	t.Helper()
	set := token.NewFileSet()
	names, err := filepath.Glob(filepath.Join(folder, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH = "linux", "amd64"
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		ok, err := ctx.MatchFile(folder, filepath.Base(name))
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		file, err := parser.ParseFile(set, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	pkg, err := doc.NewFromFiles(set, files, path)
	if err != nil {
		t.Fatal(err)
	}
	text := func(node any) string {
		var b bytes.Buffer
		if err := (&printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 4}).Fprint(&b, set, node); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	var items []apiItem
	function := func(f *doc.Func, name string) {
		f.Decl.Body, f.Decl.Doc = nil, nil
		items = append(items, apiItem{name, "func", text(f.Decl), f.Doc})
	}
	values := func(list []*doc.Value) {
		for _, v := range list {
			v.Decl.Doc = nil
			items = append(items, apiItem{strings.Join(v.Names, ", "), v.Decl.Tok.String(), text(v.Decl), v.Doc})
		}
	}
	values(pkg.Consts)
	values(pkg.Vars)
	for _, f := range pkg.Funcs {
		function(f, f.Name)
	}
	for _, x := range pkg.Types {
		x.Decl.Doc = nil
		items = append(items, apiItem{x.Name, "type", text(x.Decl), x.Doc})
		values(x.Consts)
		values(x.Vars)
		for _, f := range x.Funcs {
			function(f, f.Name)
		}
		for _, f := range x.Methods {
			function(f, x.Name+"."+f.Name)
		}
	}
	return items
}

func TestWebsiteAPI(t *testing.T) {
	folder := os.Getenv("OUTPOST_FACTS_DIR")
	if folder == "" {
		t.Skip("set OUTPOST_FACTS_DIR")
	}
	value := map[string]any{
		"json": map[string][]jsonField{
			"report":       jsonFields(reflect.TypeFor[jsonReport]()),
			"summary":      jsonFields(reflect.TypeFor[statusSummary]()),
			"resource":     jsonFields(reflect.TypeFor[resourceRow]()),
			"operation":    jsonFields(reflect.TypeFor[operation]()),
			"finding":      jsonFields(reflect.TypeFor[doctor.Finding]()),
			"measurements": jsonFields(reflect.TypeFor[doctor.Measurements]()),
			"last":         jsonFields(reflect.TypeOf(resources.ScriptStatus{}.Last)),
			"tool":         jsonFields(reflect.TypeFor[toolInfo]()),
			"job":          jsonFields(reflect.TypeFor[jobInfo]()),
		},
		"outpost":     apiItems(t, "../..", "github.com/starbayhq/outpost"),
		"testsupport": apiItems(t, "../../testsupport", "github.com/starbayhq/outpost/testsupport"),
		"resources":   apiItems(t, "../resources", "github.com/starbayhq/outpost/internal/resources"),
		"system":      apiItems(t, "../system", "github.com/starbayhq/outpost/internal/system"),
		"config":      apiItems(t, "../config", "github.com/starbayhq/outpost/internal/config"),
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(value); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "api.json"), b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}
