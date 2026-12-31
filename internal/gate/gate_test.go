package gate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root, example = "../..", "examples/session/uiproof.json"

// change copies the real module, edits one file, and builds the copy.
func change(t *testing.T, file, old, new string) (Receipt, error) {
	t.Helper()
	dir := t.TempDir()
	if _, err := snapshot(root, dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, file)
	data, err := os.ReadFile(path)
	if err != nil && old != "" {
		t.Fatal(err)
	}
	if old != "" && strings.Count(string(data), old) != 1 {
		t.Fatalf("%q is not in %s exactly once", old, file)
	}
	text := new
	if old != "" {
		text = strings.Replace(string(data), old, new, 1)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "out/session"), []byte("an earlier build"), 0o755); err != nil {
		t.Fatal(err)
	}
	receipt, err := Build(context.Background(), Options{Root: dir, Config: example})
	_, statErr := os.Stat(filepath.Join(dir, "out/session"))
	if built := statErr == nil; built != (receipt.Status == StatusProved) {
		t.Fatalf("status %s but a binary is there: %v", receipt.Status, built)
	}
	return receipt, err
}

func TestUnverifiedSourceIsNeverBuilt(t *testing.T) {
	const feature = "examples/session/proof/features/hierarchy_row.feature"
	for name, c := range map[string]struct{ file, old, new, says string }{
		"unbound step":       {feature, "Then the row shows the failure\n", "Then the row is tidy\n", "no clause is bound to Then \"the row is tidy\""},
		"feature not loaded": {"examples/session/proof/features/extra.feature", "", "Feature: x\nScenario: y\nGiven a\nWhen b\nThen c\n", "no result for"},
		"skip tag":           {feature, "  Scenario: The surface never lies", "  @skip\n  Scenario: The surface never lies", "@skip"},
		"state limit":        {example, `"max_states": 100000`, `"max_states": 100`, "not covered"},
		"import":             {"async/async.go", `import "github.com/darrenoakey/uiproof/async/slotrule"`, "import (\n\t_ \"time\"\n\t\"github.com/darrenoakey/uiproof/async/slotrule\"\n)", "escape hatch"},
		"package variable":   {"async/panel.go", "package async\n", "package async\n\nvar opened int\n", "package variable"},
		"build variant":      {"async/slot_darwin.go", "", "package async\n", "escape hatch"},
		"directive":          {"async/panel.go", "package async\n", "package async\n\n//go:noinline\nfunc f() {}\n", "directive"},
		"contract edited":    {"async/slotrule/slotrule.go", "// @ ensures next == Idle\n", "", "audit failed"},
		"trusted assumption": {"async/slotrule/goproof.spec.json", `"assumptions": []`, `"assumptions": [{"id":"X"}]`, "assumptions"},
		"obligation missing": {example, `"SLOT-RESET", `, "", "expected exactly"},
		"does not compile":   {"examples/session/app/main.go", "func main() {", "func main() { nonsense", "nonsense"},
	} {
		t.Run(name, func(t *testing.T) {
			receipt, err := change(t, c.file, c.old, c.new)
			if err == nil || receipt.Status != StatusUnverified || !strings.Contains(receipt.Problem, c.says) {
				t.Fatalf("status %s, problem %q", receipt.Status, receipt.Problem)
			}
		})
	}
}

func TestTheExampleIsProvedAndBuilt(t *testing.T) {
	receipt, err := change(t, "README.md", "", "changed\n")
	if err != nil || receipt.Status != StatusProved || receipt.BinarySHA256 == "" || len(receipt.Scalar) != 4 || len(receipt.Models) != 2 {
		t.Fatalf("%v %+v", err, receipt)
	}
}

func TestEveryDeliberateFaultIsRefused(t *testing.T) {
	config, err := Load(root, example)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := snapshot(root, dir); err != nil {
		t.Fatal(err)
	}
	for _, mutant := range config.Mutants {
		if _, err := CheckMutant(context.Background(), Options{Root: dir, Config: example}, mutant); err != nil {
			t.Error(err)
		}
	}
	harmless := Mutant{Name: config.Mutants[0].Name, Scenario: "The surface never lies", Events: 1}
	if _, err := CheckMutant(context.Background(), Options{Root: dir, Config: example}, harmless); err == nil {
		t.Error("a fault found for the wrong reason was accepted")
	}
}

func TestConfigurationIsStrict(t *testing.T) {
	good, err := os.ReadFile(filepath.Join(root, example))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseConfig(good); err != nil {
		t.Fatal(err)
	}
	for old, new := range map[string]string{
		`"name": "session"`:                    `"name": "../session"`,
		`"app": "examples`:                     `"app": "../examples`,
		`"limits"`:                             `"skip": true, "limits"`,
		`"solve_seconds": 10`:                  `"solve_seconds": 0`,
		`"transitions": ["async", "async/slot`: `"transitions": ["async", "./async/slot`,
	} {
		if _, err := parseConfig([]byte(strings.Replace(string(good), old, new, 1))); err == nil {
			t.Errorf("accepted %s", new)
		}
	}
}
