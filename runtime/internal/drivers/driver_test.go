package drivers_test

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

func b28Table() []string {
	return []string{
		"VerifyAccess(ctx context.Context, credentials Credentials) (Access, error)",
		"CreateLocation(ctx context.Context, location Location) (LocationRef, error)",
		"AttachEnvironment(ctx context.Context, location LocationRef, environment Environment) (EnvironmentRef, error)",
		"Deploy(ctx context.Context, environment EnvironmentRef, image ImageRef) (Release, error)",
		"ApplyScaling(ctx context.Context, environment EnvironmentRef, scaling Scaling) error",
		"Wake(ctx context.Context, environment EnvironmentRef) error",
		"Sleep(ctx context.Context, environment EnvironmentRef) error",
		"Schedule(ctx context.Context, environment EnvironmentRef, wake Wake) error",
		"Unschedule(ctx context.Context, environment EnvironmentRef, wakeID string) error",
		"Pause(ctx context.Context, environment EnvironmentRef, target Target) error",
		"Stop(ctx context.Context, environment EnvironmentRef, target Target) error",
		"EmergencyStop(ctx context.Context, environment EnvironmentRef) error",
		"Health(ctx context.Context, environment EnvironmentRef) (Health, error)",
		"Metrics(ctx context.Context, environment EnvironmentRef) (Metrics, error)",
		"EstimateCost(ctx context.Context, environment EnvironmentRef, scaling Scaling) (Estimate, error)",
		"Inventory(ctx context.Context, location LocationRef) ([]Item, error)",
		"Remove(ctx context.Context, environment EnvironmentRef) (Removed, error)",
	}
}

func neutralTypes() map[string]string {
	return map[string]string{ //nolint:gosec // type names, not credentials
		"Credentials": "struct{Source string}",
		"Access":      "struct{Missing []string; Extra []string}",
		"Location":    "struct{Account string; Region string; Tags map[string]string}",
		"LocationRef": "struct{ID string}",
		"Environment": "struct{Name string; Company string; Tags map[string]string; Settings map[string]string; " +
			"Application string; Project string; Attached string; Claim bool}",
		"OwnerChecker":   "interface{CheckOwner(ctx context.Context, location Location, environment Environment) error}",
		"EnvironmentRef": "struct{Location LocationRef; ID string}",
		"ImageRef":       "struct{Repository string; Digest string; Payload []byte; Signature []byte}",
		"Release":        "struct{Digest string; Kept []string}",
		"Scaling":        "struct{Lanes int; Reserved int; MemoryMB int; SleepAfter time.Duration}",
		"Wake":           "struct{ID string; Kind string; Target string; At time.Time; Every time.Duration}",
		"Target":         "struct{Agent string; Run string}",
		"Health":         "struct{Code string; LastSeen time.Time}",
		"Metrics":        "map[string]float64",
		"Estimate":       "struct{Label string; Currency string; Monthly float64; Basis []string}",
		"Item":           "struct{Kind string; ID string; Tags map[string]string}",
		"Removed":        "struct{Stopped []Item; KeptData []Item}",
	}
}

func render(t *testing.T, set *token.FileSet, node ast.Node) string {
	t.Helper()
	var out bytes.Buffer
	if err := printer.Fprint(&out, set, node); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func parseContract(t *testing.T) (*token.FileSet, *ast.File) {
	t.Helper()
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "driver.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return set, file
}

func methodsOf(t *testing.T, set *token.FileSet, file *ast.File) []string {
	t.Helper()
	var methods []string
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.TypeSpec)
		if !ok || spec.Name.Name != "Driver" {
			return true
		}
		for _, field := range spec.Type.(*ast.InterfaceType).Methods.List {
			signature := strings.TrimPrefix(render(t, set, field.Type), "func")
			methods = append(methods, field.Names[0].Name+signature)
		}
		return false
	})
	return methods
}

func structOf(t *testing.T, set *token.FileSet, expr ast.Expr) string {
	t.Helper()
	if seam, ok := expr.(*ast.InterfaceType); ok {
		method := seam.Methods.List[0]
		return "interface{" + method.Names[0].Name + strings.TrimPrefix(render(t, set, method.Type), "func") + "}"
	}
	shape, ok := expr.(*ast.StructType)
	if !ok {
		return render(t, set, expr)
	}
	var fields []string
	for _, field := range shape.Fields.List {
		for _, name := range field.Names {
			fields = append(fields, name.Name+" "+render(t, set, field.Type))
		}
	}
	return "struct{" + strings.Join(fields, "; ") + "}"
}

func checkTypes(t *testing.T, set *token.FileSet, file *ast.File) {
	t.Helper()
	frozen := neutralTypes()
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.TypeSpec)
		if !ok || spec.Name.Name == "Driver" {
			return true
		}
		want, known := frozen[spec.Name.Name]
		if got := structOf(t, set, spec.Type); !known || got != want {
			t.Errorf("type %s is %s, the contract freezes %q", spec.Name.Name, got, want)
		}
		delete(frozen, spec.Name.Name)
		return true
	})
	for name := range frozen {
		t.Errorf("type %s of the contract is missing", name)
	}
}

// @obligation AC-1 AC-45
func TestDriverMatchesTheB28Table(t *testing.T) {
	set, file := parseContract(t)
	if got := methodsOf(t, set, file); !slices.Equal(got, b28Table()) {
		t.Fatalf("Driver is not the B28 table in order:\n got  %q\n want %q", got, b28Table())
	}
	checkTypes(t, set, file)
	if drivers.EstimateLabel != "estimate" || drivers.WakeOnce != "once" || drivers.WakeEvery != "every" {
		t.Fatal("the estimate label or the wake kinds drifted from the contract")
	}
	pinned, unsupported := drivers.ErrPinned, drivers.ErrNotSupported
	if pinned == nil || unsupported == nil || errors.Is(pinned, unsupported) {
		t.Fatal("ErrPinned and ErrNotSupported must be two distinct errors")
	}
}

// @obligation AC-2
func TestNoCloudWordInTheContract(t *testing.T) {
	words := []string{"aws", "lambda", "dynamo", "s3", "gateway", "azure", "gcp"}
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		text, err := fs.ReadFile(os.DirFS("."), source)
		if err != nil {
			t.Fatal(err)
		}
		scanned++
		lower := strings.ToLower(string(text))
		for _, word := range words {
			if strings.Contains(lower, word) {
				t.Errorf("%s names %q; the contract stays free of provider words", source, word)
			}
		}
	}
	if scanned == 0 {
		t.Fatal("no source of the contract was scanned")
	}
	set, file := parseContract(t)
	if got := methodsOf(t, set, file); len(got) != len(b28Table()) {
		t.Fatalf("the method set has %d methods, the B28 table has %d", len(got), len(b28Table()))
	}
}
