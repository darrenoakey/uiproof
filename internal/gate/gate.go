package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/darrenoakey/uiproof/spec"
)

// The verdicts of a run.
const (
	StatusProved     = "proved"     // everything held and the application was built
	StatusViolated   = "violated"   // a scenario or a scalar contract is broken
	StatusUnverified = "unverified" // no verdict: a limit, a tool, or an escape hatch
)

// violation marks an error that is a real finding, not a missing verdict.
type violation struct{ error }

// Receipt records what one run established. It is written for refusals too.
type Receipt struct {
	Schema       string           `json:"schema"`
	Name         string           `json:"name"`
	Status       string           `json:"status"`
	Problem      string           `json:"problem,omitempty"`
	Mutant       string           `json:"mutant,omitempty"`
	Source       string           `json:"source_sha256"`
	Commit       string           `json:"commit"` // with "+changes" when the tree differs from it
	Checker      CheckerPin       `json:"goproof"`
	Scalar       []Obligation     `json:"scalar"`
	Models       []spec.Report    `json:"models"`
	Binary       string           `json:"binary,omitempty"`
	BinarySHA256 string           `json:"binary_sha256,omitempty"`
	Milliseconds map[string]int64 `json:"milliseconds"`
	NotProved    []string         `json:"not_proved"`

	scalarOutput string
}

// notProved goes into every receipt, so a green run is not read as more than it is.
var notProved = []string{
	"behaviour beyond each model's bounds: a model verdict is exhaustive only within them",
	"that a host performs effects in order and passes every event on (ordinary tests only)",
	"any browser: no browser was run, so DOM, focus and event behaviour are unchecked",
	"physical paint: a commit means the host was handed the view, not that a frame reached a screen",
	"the Go compiler, the GoProof checker and the meaning of each clause, which are trusted",
}

// Options selects one run.
type Options struct {
	Root   string // the module directory
	Config string // the configuration, relative to Root
	Mutant string // apply this deliberate fault first; such a run never installs a binary
}

// Load reads a configuration.
func Load(root, path string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return Config{}, err
	}
	c, err := parseConfig(data)
	if err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Build proves everything and then builds. The previous binary is removed
// first, so a refusal never leaves one that looks current.
func Build(ctx context.Context, o Options) (Receipt, error) {
	c, err := Load(o.Root, o.Config)
	if err != nil {
		return Receipt{Status: StatusUnverified, Problem: err.Error()}, err
	}
	receipt := Receipt{Schema: "uiproof.receipt/1", Name: c.Name, Status: StatusUnverified, Mutant: o.Mutant, Checker: Pin,
		Scalar: []Obligation{}, Models: []spec.Report{}, Milliseconds: map[string]int64{}, NotProved: notProved}
	// The build runs inside the snapshot, so the output needs a full path.
	if o.Root, err = filepath.Abs(o.Root); err != nil {
		return receipt, err
	}
	out := filepath.Join(o.Root, "out")
	name := c.Name
	if o.Mutant != "" {
		name += "." + o.Mutant
	}
	binary, record := filepath.Join(out, name), filepath.Join(out, name+".receipt.json")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return receipt, err
	}
	for _, stale := range []string{binary, record} {
		if err := os.Remove(stale); err != nil && !errors.Is(err, os.ErrNotExist) {
			return receipt, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.Limits.CommandSeconds)*time.Second)
	defer cancel()

	err = receipt.fill(ctx, o, c, binary)
	var found violation
	switch {
	case err == nil:
		receipt.Status = StatusProved
	case errors.As(err, &found):
		receipt.Status = StatusViolated
	}
	if err != nil {
		receipt.Problem = err.Error()
	}
	data, jsonErr := json.MarshalIndent(receipt, "", "  ")
	if jsonErr == nil {
		jsonErr = os.WriteFile(record, append(data, '\n'), 0o644)
	}
	if jsonErr != nil {
		os.Remove(binary)
		receipt.Status = StatusUnverified
	}
	return receipt, errors.Join(err, jsonErr)
}

func (r *Receipt) timed(what string, began time.Time) {
	r.Milliseconds[what] = time.Since(began).Milliseconds()
}

func (r *Receipt) fill(ctx context.Context, o Options, c Config, binary string) error {
	defer r.timed("total", time.Now())
	work, err := os.MkdirTemp("", "uiproof-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	source := filepath.Join(work, "source")
	r.Commit = commit(ctx, o.Root)
	if r.Source, err = snapshot(o.Root, source); err != nil {
		return err
	}
	// The snapshot decides, not the file read earlier.
	if again, err := Load(source, o.Config); err != nil || fmt.Sprint(again) != fmt.Sprint(c) {
		return errors.Join(errors.New("the configuration changed during the run"), err)
	}
	if o.Mutant != "" {
		if err := plant(source, c, o.Mutant); err != nil {
			return err
		}
	}
	run := runner{dir: source, env: goEnv("CGO_ENABLED=0", "GOPROXY=off")}

	began := time.Now()
	if err := checkSource(ctx, run, c); err != nil {
		return err
	}
	r.timed("source", began)

	// Both lanes always run: a finding in one must not hide the other's.
	began = time.Now()
	scalar, output, scalarErr := proveScalars(ctx, run, c)
	r.Scalar, r.scalarOutput = append(r.Scalar, scalar...), output
	r.timed("goproof", began)
	modelErr := r.proveModels(ctx, run, c, filepath.Join(work, "proof"))
	if err := errors.Join(modelErr, scalarErr); err != nil {
		return err
	}
	if o.Mutant != "" {
		return errors.New("the deliberate fault was not found")
	}

	began = time.Now()
	fresh := binary + ".partial"
	defer os.Remove(fresh)
	if built := run.run(ctx, "go", "build", "-trimpath", "-o", fresh, "./"+c.App); built.err != nil {
		return built.failure()
	}
	r.timed("build", began)
	if r.BinarySHA256, err = fileSHA(fresh); err != nil {
		return err
	}
	r.Binary = "out/" + c.Name
	return os.Rename(fresh, binary)
}

// checkSource refuses escape hatches, and an application or proof that does not
// use every transition package.
func checkSource(ctx context.Context, run runner, c Config) error {
	module := run.run(ctx, "go", "list", "-m")
	if module.err != nil {
		return module.failure()
	}
	path := strings.TrimSpace(module.stdout)
	if err := checkPure(run.dir, path, c.Transitions); err != nil {
		return err
	}
	for _, program := range []string{c.App, c.Proof} {
		deps := run.run(ctx, "go", "list", "-deps", "./"+program)
		if deps.err != nil {
			return deps.failure()
		}
		used := strings.Split(deps.stdout, "\n")
		for _, transition := range c.Transitions {
			if !slices.Contains(used, path+"/"+transition) {
				return fmt.Errorf("%s does not use the transition package %s", program, transition)
			}
		}
	}
	for scalar := range c.Scalar {
		if !slices.Contains(c.Transitions, scalar) {
			return fmt.Errorf("scalar package %s is not one of the transitions", scalar)
		}
	}
	return nil
}

func (r *Receipt) proveModels(ctx context.Context, run runner, c Config, program string) error {
	began := time.Now()
	if built := run.run(ctx, "go", "build", "-trimpath", "-o", program, "./"+c.Proof); built.err != nil {
		return built.failure()
	}
	r.timed("model_compile", began)

	began = time.Now()
	limit := time.Duration(c.Limits.ModelSeconds) * time.Second
	ctx, cancel := context.WithTimeout(ctx, limit+5*time.Second)
	defer cancel()
	done := run.run(ctx, program, "-max-states", fmt.Sprint(c.Limits.MaxStates), "-timeout", limit.String())
	r.timed("model", began)
	decoder := json.NewDecoder(bytes.NewReader([]byte(done.stdout)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&r.Models); err != nil {
		return fmt.Errorf("the proof program gave no report: %w", errors.Join(err, done.err))
	}
	if err := complete(filepath.Join(run.dir, c.Proof, "features"), r.Models); err != nil {
		return err
	}
	switch code := spec.ExitCode(r.Models); {
	case code == 1:
		return violation{errors.New("a scenario is violated")}
	case code != 0:
		var why []string
		for _, report := range r.Models {
			for _, result := range report.Results {
				if result.Detail != "" {
					why = append(why, fmt.Sprintf("%s:%d %s", result.File, result.Line, result.Detail))
				}
			}
		}
		return fmt.Errorf("a scenario has no verdict: %s", strings.Join(why, "; "))
	case done.err != nil:
		return fmt.Errorf("the proof program reported success but failed: %w", done.failure())
	}
	return nil
}

// complete requires a result for exactly the scenarios on disk, each from the
// file as it is now. Without it, a feature nobody loads would pass unnoticed.
func complete(dir string, reports []spec.Report) error {
	wanted := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".feature") {
			return fmt.Errorf("features/%s is not a feature file", entry.Name())
		}
		path := filepath.Join(dir, entry.Name())
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum, err := fileSHA(path)
		if err != nil {
			return err
		}
		feature, err := spec.ParseFeature("features/"+entry.Name(), string(text))
		if err != nil {
			return err
		}
		for _, scenario := range feature.Scenarios {
			wanted[fmt.Sprintf("%s:%d %s %s", feature.File, scenario.Line, scenario.Name, sum)] = true
		}
	}
	for _, report := range reports {
		if report.Schema != spec.Schema {
			return fmt.Errorf("report format %q, expected %q", report.Schema, spec.Schema)
		}
		if report.Problem != "" {
			return fmt.Errorf("model %s: %s", report.Suite, report.Problem)
		}
		for _, result := range report.Results {
			key := fmt.Sprintf("%s:%d %s %s", result.File, result.Line, result.Scenario, result.FileSHA256)
			if !wanted[key] {
				return fmt.Errorf("a result for %s, which is not a scenario on disk or came twice", key)
			}
			delete(wanted, key)
		}
	}
	for key := range wanted {
		return fmt.Errorf("no result for %s", key)
	}
	return nil
}

func plant(source string, c Config, name string) error {
	at := slices.IndexFunc(c.Mutants, func(m Mutant) bool { return m.Name == name })
	if at < 0 {
		return fmt.Errorf("no mutant is named %q", name)
	}
	m := c.Mutants[at]
	path := filepath.Join(source, m.File)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if n := strings.Count(string(data), m.Old); n != 1 {
		return fmt.Errorf("mutant %s: its text occurs %d times in %s, not once", name, n, m.File)
	}
	return os.WriteFile(path, []byte(strings.Replace(string(data), m.Old, m.New, 1)), 0o644)
}

// commit names the source commit for the receipt; the source digest is what
// binds the receipt to the code.
func commit(ctx context.Context, root string) string {
	git := runner{dir: root, env: append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")}
	head, status := git.run(ctx, "git", "rev-parse", "HEAD"), git.run(ctx, "git", "status", "--porcelain")
	if head.err != nil || status.err != nil {
		return "none"
	}
	if status.stdout != "" {
		return strings.TrimSpace(head.stdout) + "+changes"
	}
	return strings.TrimSpace(head.stdout)
}

// CheckMutant runs one deliberate fault and returns an error unless it was
// refused for the expected reason with the expected shortest trace.
func CheckMutant(ctx context.Context, o Options, m Mutant) (Receipt, error) {
	o.Mutant = m.Name
	receipt, err := Build(ctx, o)
	if receipt.Status != StatusViolated {
		return receipt, fmt.Errorf("mutant %s was not found: %w", m.Name, err)
	}
	events := 0
	for _, report := range receipt.Models {
		for _, result := range report.Results {
			if result.Scenario == m.Scenario && result.Violation != nil {
				events = len(result.Violation.Trace)
			}
		}
	}
	if events != m.Events {
		return receipt, fmt.Errorf("mutant %s: %q has a shortest trace of %d event(s), expected %d (0 means not violated)", m.Name, m.Scenario, events, m.Events)
	}
	failed := func(ob Obligation) bool { return ob.ID == m.Obligation && ob.Status == "counterexample" }
	if m.Obligation != "" && !slices.ContainsFunc(receipt.Scalar, failed) {
		return receipt, fmt.Errorf("mutant %s: GoProof did not refute %s", m.Name, m.Obligation)
	}
	return receipt, nil
}

// Print writes the receipt for a person.
func (r Receipt) Print(w *os.File) {
	fmt.Fprint(w, r.scalarOutput)
	for _, report := range r.Models {
		report.Print(w)
	}
	fmt.Fprintf(w, "%s: %s", r.Name, r.Status)
	if r.Mutant != "" {
		fmt.Fprintf(w, " (with deliberate fault %s)", r.Mutant)
	}
	if r.Binary != "" {
		fmt.Fprintf(w, ", built %s sha256 %s", r.Binary, r.BinarySHA256)
	} else {
		fmt.Fprintf(w, ", nothing built: %s", r.Problem)
	}
	fmt.Fprintf(w, "\nmilliseconds: %v\n", r.Milliseconds)
}
