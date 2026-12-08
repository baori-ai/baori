package conformance_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/baori-ai/baori/runtime/"

const internalDir = "../.."

type embedded struct {
	dir, name string
}

type rawStruct struct {
	tags  []string
	embed []embedded
}

type goStruct struct {
	dir, name string
	tags      []string
}

func jsonName(field *ast.Field) (string, bool) {
	if field.Tag == nil {
		if len(field.Names) == 1 && field.Names[0].IsExported() {
			return field.Names[0].Name, true
		}
		return "", false
	}
	tag, err := strconv.Unquote(field.Tag.Value)
	if err != nil {
		return "", false
	}
	name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
	if name == "-" {
		return "", false
	}
	if name == "" && len(field.Names) == 1 && field.Names[0].IsExported() {
		return field.Names[0].Name, true
	}
	return name, name != ""
}

func importDirs(file *ast.File, dir string) map[string]string {
	dirs := map[string]string{}
	for _, spec := range file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		if !strings.HasPrefix(path, module+"internal/") {
			continue
		}
		alias := filepath.Base(path)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		dirs[alias] = filepath.Join(internalDir, strings.TrimPrefix(path, module+"internal/"))
	}
	dirs[""] = dir
	return dirs
}

func embeddedRef(expr ast.Expr, dirs map[string]string) (embedded, bool) {
	switch typed := expr.(type) {
	case *ast.Ident:
		return embedded{dir: dirs[""], name: typed.Name}, true
	case *ast.SelectorExpr:
		pkg, ok := typed.X.(*ast.Ident)
		if !ok || dirs[pkg.Name] == "" {
			return embedded{}, false
		}
		return embedded{dir: dirs[pkg.Name], name: typed.Sel.Name}, true
	case *ast.StarExpr:
		return embeddedRef(typed.X, dirs)
	}
	return embedded{}, false
}

func readStruct(spec *ast.StructType, dirs map[string]string) rawStruct {
	var raw rawStruct
	for _, field := range spec.Fields.List {
		if len(field.Names) == 0 && field.Tag == nil {
			if ref, ok := embeddedRef(field.Type, dirs); ok {
				raw.embed = append(raw.embed, ref)
			}
			continue
		}
		if name, ok := jsonName(field); ok {
			raw.tags = append(raw.tags, name)
		}
	}
	return raw
}

// readType keeps a struct's fields, and a type alias of another package's type as that type embedded, so an alias
// such as egret.ReportAsks = asks.Report reads with the fields of the type it names.
func readType(spec *ast.TypeSpec, dirs map[string]string, found map[string]rawStruct) {
	if structType, isStruct := spec.Type.(*ast.StructType); isStruct {
		found[spec.Name.Name] = readStruct(structType, dirs)
	}
	if ref, ok := embeddedRef(spec.Type, dirs); ok && spec.Assign.IsValid() {
		found[spec.Name.Name] = rawStruct{embed: []embedded{ref}}
	}
}

func parseDir(dir string) (map[string]rawStruct, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	found := map[string]rawStruct{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		dirs := importDirs(file, dir)
		ast.Inspect(file, func(node ast.Node) bool {
			if spec, ok := node.(*ast.TypeSpec); ok {
				readType(spec, dirs, found)
			}
			return true
		})
	}
	return found, nil
}

type scanner struct {
	parsed map[string]map[string]rawStruct
}

func (s *scanner) dir(dir string) (map[string]rawStruct, error) {
	if known, ok := s.parsed[dir]; ok {
		return known, nil
	}
	found, err := parseDir(dir)
	if err != nil {
		return nil, err
	}
	s.parsed[dir] = found
	return found, nil
}

func (s *scanner) tagsOf(dir, name string, depth int) []string {
	structs, err := s.dir(dir)
	if err != nil || depth > 4 {
		return nil
	}
	raw := structs[name]
	tags := slices.Clone(raw.tags)
	for _, ref := range raw.embed {
		tags = append(tags, s.tagsOf(ref.dir, ref.name, depth+1)...)
	}
	slices.Sort(tags)
	return tags
}

func (s *scanner) structs(dir string) ([]goStruct, error) {
	structs, err := s.dir(dir)
	if err != nil {
		return nil, err
	}
	var all []goStruct
	for name := range structs {
		all = append(all, goStruct{dir: dir, name: name, tags: s.tagsOf(dir, name, 0)})
	}
	slices.SortFunc(all, func(a, b goStruct) int { return strings.Compare(a.name, b.name) })
	return all, nil
}

type objectShape struct {
	at    string
	props []string
}

func objectShapes(t *testing.T, raw []byte) []objectShape {
	t.Helper()
	var doc struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("reading a protocol schema: %v", err)
	}
	keys := func(m map[string]json.RawMessage) []string {
		names := make([]string, 0, len(m))
		for name := range m {
			names = append(names, name)
		}
		slices.Sort(names)
		return names
	}
	shapes := []objectShape{{at: "the root", props: keys(doc.Properties)}}
	for name, def := range doc.Defs {
		shapes = append(shapes, objectShape{at: "$defs/" + name, props: keys(def.Properties)})
	}
	slices.SortFunc(shapes, func(a, b objectShape) int { return strings.Compare(a.at, b.at) })
	return shapes
}

func difference(a, b []string) []string {
	var out []string
	for _, name := range a {
		if !slices.Contains(b, name) {
			out = append(out, name)
		}
	}
	return out
}

func overlap(a, b []string) int {
	return len(a) - len(difference(a, b))
}

func matchShape(shape objectShape, candidates []goStruct) string {
	best := goStruct{}
	for _, candidate := range candidates {
		if slices.Equal(candidate.tags, shape.props) {
			return ""
		}
		if overlap(shape.props, candidate.tags) > overlap(shape.props, best.tags) {
			best = candidate
		}
	}
	if best.name == "" {
		return fmt.Sprintf("%s: no Go struct has any of its fields %v", shape.at, shape.props)
	}
	return fmt.Sprintf("%s: no Go struct has exactly its fields; nearest %s.%s lacks %v and has extra %v",
		shape.at, filepath.Base(best.dir), best.name, difference(shape.props, best.tags),
		difference(best.tags, shape.props))
}
