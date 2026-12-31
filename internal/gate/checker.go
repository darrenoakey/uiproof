package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Pin is the independently released checker this version of UIProof uses. Its
// digest was reproduced from the public module, and any other binary is refused.
var Pin = CheckerPin{
	Module: "github.com/darrenoakey/goproof/cmd/goproof-native", Version: "v0.2.0-alpha.1",
	Go: "go1.27.1", Platform: "darwin/arm64",
	SHA256: "e4a4495e6d1695b32ddac8ce43071c4dde01de09d7244df7608ce44579fc5269",
}

// CheckerPin identifies one build of GoProof.
type CheckerPin struct {
	Module   string `json:"module"`
	Version  string `json:"version"`
	Go       string `json:"go"`
	Platform string `json:"platform"`
	SHA256   string `json:"sha256"`
}

func checkerPath() (string, error) {
	cache, err := os.UserCacheDir()
	return filepath.Join(cache, "uiproof", "goproof", Pin.SHA256, "goproof-native"), err
}

// Setup installs the pinned checker from its public module. It keeps the build
// only if the digest is the pinned one.
func Setup(ctx context.Context) (string, error) {
	path, err := checkerPath()
	if err != nil {
		return "", err
	}
	if sum, err := fileSHA(path); err == nil && sum == Pin.SHA256 {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	scratch, err := os.MkdirTemp(filepath.Dir(path), "build-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	r := runner{dir: scratch, env: goEnv("GOBIN="+scratch, "CGO_ENABLED=0")}
	if out := r.run(ctx, "go", "install", "-trimpath", Pin.Module+"@"+Pin.Version); out.err != nil {
		return "", out.failure()
	}
	built := filepath.Join(scratch, "goproof-native")
	if sum, err := fileSHA(built); err != nil || sum != Pin.SHA256 {
		return "", fmt.Errorf("the built checker is %s, the pin is %s (%v)", sum, Pin.SHA256, err)
	}
	return path, os.Rename(built, path)
}

// Obligation is GoProof's verdict on one function.
type Obligation struct {
	Package string `json:"package"`
	ID      string `json:"id"`
	Func    string `json:"func"`
	Status  string `json:"status"`
	At      string `json:"at"`
	Reason  string `json:"reason"`
}

var verdictLine = regexp.MustCompile(`^  (proved|counterexample|unknown) (\S+) (\S+) (\S+): (.*)$`)

// proveScalars runs the pinned checker on every scalar package. Anything short
// of exactly the expected obligations, all proved, is an error.
func proveScalars(ctx context.Context, r runner, c Config) (all []Obligation, output string, err error) {
	if got := runtime.GOOS + "/" + runtime.GOARCH; got != Pin.Platform {
		return nil, "", fmt.Errorf("unsupported: the pinned checker is for %s, this is %s", Pin.Platform, got)
	}
	checker, err := checkerPath()
	if err != nil {
		return nil, "", err
	}
	if sum, err := fileSHA(checker); err != nil || sum != Pin.SHA256 {
		return nil, "", fmt.Errorf("the pinned checker is not installed (%s); run: uiproof setup", checker)
	}
	root := r.run(ctx, "go", "env", "GOROOT")
	if root.err != nil {
		return nil, "", root.failure()
	}
	goroot := strings.TrimSpace(root.stdout)
	r.env = append(slices.Clone(r.env), "GOROOT="+goroot, "GOTOOLCHAIN=local", "PATH="+filepath.Join(goroot, "bin")+":"+os.Getenv("PATH"))

	packages := []string{}
	for path := range c.Scalar {
		packages = append(packages, path)
	}
	slices.Sort(packages)
	var problems []error
	for _, path := range packages {
		if err := noAssumptions(filepath.Join(r.dir, path, "goproof.spec.json")); err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		done := r.run(ctx, checker, "-dir", path, "-solve-timeout", fmt.Sprintf("%ds", c.Limits.SolveSeconds))
		output += done.stdout + done.stderr
		var ids []string
		violated, undecided := false, false
		for _, line := range strings.Split(done.stdout, "\n") {
			m := verdictLine.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			all = append(all, Obligation{path, m[2], m[3], m[1], m[4], m[5]})
			ids = append(ids, m[2])
			violated = violated || m[1] == "counterexample"
			undecided = undecided || m[1] != "proved"
		}
		want := slices.Clone(c.Scalar[path])
		slices.Sort(want)
		slices.Sort(ids)
		switch {
		case violated:
			problems = append(problems, violation{fmt.Errorf("%s: GoProof found a counterexample", path)})
		case done.err != nil:
			problems = append(problems, fmt.Errorf("%s: %w", path, done.failure()))
		case undecided || !slices.Equal(ids, want):
			problems = append(problems, fmt.Errorf("%s: GoProof decided %v, expected exactly %v", path, ids, want))
		}
	}
	return all, output, errors.Join(problems...)
}

// noAssumptions refuses a GoProof spec that trusts anything unproved.
func noAssumptions(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest struct {
		Assumptions []json.RawMessage `json:"assumptions"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if len(manifest.Assumptions) > 0 {
		return errors.New("escape hatch: the GoProof spec lists trusted assumptions")
	}
	return nil
}
