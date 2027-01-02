package sourceproof

// Directory proofs use ordinary files and the actual source-proof runtime.
// They do not require a repository, version-control tool, pin, CI system,
// signing authority, browser, or deliberate fault campaign.
import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxDirectoryFileBytes = 64 << 20

// DirectoryClock is an optional deterministic clock profile, not an implicit
// host clock. Without it, the existing engine refuses unsupported clock reads.
type DirectoryClock struct {
	EpochMS *int64 `json:"epoch_ms"`
	TimeZone string `json:"time_zone"`
	Locale string `json:"locale"`
	WallClock *bool `json:"wall_clock,omitempty"`
}

type DirectoryOptions struct {
	Strict bool
	Clock *DirectoryClock
	Input *string
}

type DirectoryContent struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// DirectoryResult describes the actual positive proof, with generic content
// digests. A caller can independently compare these with any external source
// authority. A failure or incomplete execution is never a successful proof.
type DirectoryResult struct {
	Schema string `json:"schema"`
	Status string `json:"status"`
	Problem string `json:"problem,omitempty"`
	Strict bool `json:"strict"`
	Clock *DirectoryClock `json:"clock,omitempty"`
	Source DirectoryContent `json:"source"`
	Modules map[string]DirectoryContent `json:"modules"`
	Spec DirectoryContent `json:"spec"`
	Content map[string]string `json:"content_sha256"`
	LoadedModules map[string]string `json:"loaded_modules_sha256"`
	Boundaries []string `json:"boundaries"`
	Cases []CaseReceipt `json:"cases"`
	Bound map[string]BoundReceipt `json:"bound"`
	Unexecuted []string `json:"unexecuted"`
	CoverageComplete bool `json:"coverage_complete"`
	CoverageProblem string `json:"coverage_problem,omitempty"`
	Primitives string `json:"primitives"`
	Inputs json.RawMessage `json:"inputs,omitempty"`
	InputSHA256 string `json:"input_sha256,omitempty"`
	ProofMilliseconds int64 `json:"proof_milliseconds"`
	ProofCPUMilliseconds int64 `json:"proof_cpu_milliseconds"`
}

// One run retains the actual file bytes read, not a cache or verdict from
// another run. All repeated references in this proof see exactly those bytes.
type directoryReader struct {
	root *os.Root
	files map[string]Source
}

func openDirectoryReader(dir string) (*directoryReader, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil { return nil, err }
	info, err := os.Lstat(absolute)
	if err != nil { return nil, err }
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("proof root is not an ordinary directory")
	}
	root, err := os.OpenRoot(absolute)
	if err != nil { return nil, err }
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		root.Close()
		return nil, fmt.Errorf("proof root changed while opening")
	}
	return &directoryReader{root: root, files: map[string]Source{}}, nil
}

func (r *directoryReader) read(file string) (Source, error) {
	if err := validateFile(file); err != nil { return Source{}, err }
	if source, ok := r.files[file]; ok { return source, nil }
	parts := strings.Split(file, "/")
	root := r.root
	// Open each child directory relative to the already opened parent.
	// Refuse symlink components and check the actual opened identity.
	for _, part := range parts[:len(parts)-1] {
		info, err := root.Lstat(part)
		if err != nil { return Source{}, err }
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return Source{}, fmt.Errorf("non-directory or linked proof path %q", file)
		}
		child, err := root.OpenRoot(part)
		if err != nil { return Source{}, err }
		defer child.Close()
		actual, err := child.Stat(".")
		if err != nil || !os.SameFile(info, actual) {
			return Source{}, fmt.Errorf("proof path changed while opening %q", file)
		}
		root = child
	}
	name := parts[len(parts)-1]
	info, err := root.Lstat(name)
	if err != nil { return Source{}, err }
	if !info.Mode().IsRegular() || info.Size() > maxDirectoryFileBytes {
		return Source{}, fmt.Errorf("nonregular or oversized proof file %q", file)
	}
	f, err := root.Open(name)
	if err != nil { return Source{}, err }
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) || actual.Size() != info.Size() || !actual.ModTime().Equal(info.ModTime()) {
		return Source{}, fmt.Errorf("proof file changed while opening %q", file)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxDirectoryFileBytes+1))
	if err != nil { return Source{}, err }
	after, err := f.Stat()
	if err != nil || !os.SameFile(actual, after) || after.Size() != actual.Size() || !after.ModTime().Equal(actual.ModTime()) ||
		int64(len(raw)) != actual.Size() || len(raw) > maxDirectoryFileBytes || !utf8.Valid(raw) {
		return Source{}, fmt.Errorf("proof file changed or was not valid text %q", file)
	}
	source := Source{File: file, Text: string(raw)}
	r.files[file] = source
	return source, nil
}

func contentOf(source Source) DirectoryContent {
	return DirectoryContent{File: source.File, SHA256: SHA256([]byte(source.Text))}
}

func (r *directoryReader) id(file string) (string, error) {
	source, err := r.read(file)
	if err != nil { return "", err }
	return contentOf(source).SHA256, nil
}

func (r *directoryReader) content() map[string]string {
	files := make(map[string]string, len(r.files))
	for name, source := range r.files {
		files[name] = contentOf(source).SHA256
	}
	return files
}

// Load only the actual static imports and the two explicit runtime entry
// modules. The existing runtime loader enforces this resulting allowlist.
func (r *directoryReader) modules(roots ...string) (map[string]PinnedModule, error) {
	files := map[string]PinnedModule{}
	var walk func(string) error
	walk = func(file string) error {
		if _, ok := files[file]; ok { return nil }
		source, err := r.read(file)
		if err != nil { return err }
		files[file] = PinnedModule{Text: source.Text, SHA256: contentOf(source).SHA256}
		for _, match := range sourceImport.FindAllStringSubmatch(source.Text, -1) {
			if err := walk(path.Clean(path.Join(path.Dir(file), match[1]))); err != nil { return err }
		}
		return nil
	}
	for _, file := range roots {
		if err := walk(file); err != nil { return nil, err }
	}
	return files, nil
}

// RunDirectoryProof executes every positive case declared by spec in an
// ordinary directory. kit locates the ordinary bind.mjs/primitives.mjs
// runtime modules relative to that directory (use "." if alongside it).
// No fault edits are constructed or executed in this entry point.
func RunDirectoryProof(ctx context.Context, dir, spec, kit string, opts DirectoryOptions, stderr io.Writer) (result DirectoryResult, resultErr error) {
	result = DirectoryResult{Schema: "uiproof.directory-proof/1", Status: "no verdict", Strict: opts.Strict,
		Modules: map[string]DirectoryContent{}, Cases: []CaseReceipt{}, Bound: map[string]BoundReceipt{}}
	fail := func(err error) (DirectoryResult, error) {
		result.Problem = err.Error()
		return result, err
	}
	if err := validateFile(spec); err != nil { return fail(err) }
	if kit != "." {
		if err := validateFile(kit); err != nil { return fail(err) }
	}
	reader, err := openDirectoryReader(dir)
	if err != nil { return fail(err) }
	defer reader.root.Close()
	defer func() { result.Content = reader.content() }()
	binder, primitives := path.Join(kit, "bind.mjs"), path.Join(kit, "primitives.mjs")
	files, err := reader.modules(spec, binder, primitives)
	if err != nil { return fail(err) }
	result.Spec = contentOf(reader.files[spec])
	in := NativeCaseInput{SpecFile: spec, BinderFile: binder, Files: files, Strict: opts.Strict, directoryInput: true}
	if opts.Clock != nil {
		// Copy the actual requested deterministic profile. The result records
		// that exact input, not a host clock or a later caller mutation.
		clock := *opts.Clock
		if clock.EpochMS != nil {
			epoch := *clock.EpochMS
			clock.EpochMS = &epoch
		}
		if clock.WallClock != nil {
			wall := *clock.WallClock
			clock.WallClock = &wall
		}
		profile := &ClockPin{EpochMS: clock.EpochMS, TimeZone: clock.TimeZone, Locale: clock.Locale, WallClock: clock.WallClock}
		in.clock, err = profile.validated()
		if err != nil { return fail(err) }
		in.clockProfileOnly = !profile.permitsWallClock()
		in.clockZone, err = time.LoadLocation(profile.TimeZone)
		if err != nil { return fail(err) }
		result.Clock = &clock
	}
	session, err := openNativeSession(ctx, in, stderr)
	if err != nil { return fail(err) }
	defer session.close()
	h := session.host
	actualFile, err := h.spec.Get("file")
	if err != nil || !actualFile.IsString() { return fail(fmt.Errorf("actual proof source file missing")) }
	in.Source, err = reader.read(actualFile.String())
	if err != nil { return fail(err) }
	result.Source = contentOf(in.Source)
	actualModules, err := h.spec.Get("modules")
	if err != nil { return fail(err) }
	in.Modules = map[string]Source{}
	for _, name := range actualModules.Keys() {
		file, err := actualModules.Get(name)
		if err != nil || !file.IsString() { return fail(fmt.Errorf("actual proof module path invalid")) }
		source, err := reader.read(file.String())
		if err != nil { return fail(err) }
		in.Modules[name] = source
		result.Modules[name] = contentOf(source)
	}
	if err := h.checkSourceInputs(in); err != nil { return fail(err) }
	cases, err := h.spec.Get("cases")
	if err != nil || !cases.IsArray() { return fail(fmt.Errorf("actual proof cases missing")) }
	names, err := objectNames(cases)
	if err != nil || len(names) == 0 || !exactNames(names, names) { return fail(fmt.Errorf("invalid positive scenario declarations")) }
	boundaries, err := h.spec.Get("boundaries")
	if err != nil || !boundaries.IsArray() { return fail(fmt.Errorf("actual proof boundaries missing")) }
	result.Boundaries = []string{}
	for i := 0; i < boundaries.Len(); i++ {
		v, err := boundaries.Index(i)
		if err != nil || !v.IsString() { return fail(fmt.Errorf("actual proof boundary invalid")) }
		result.Boundaries = append(result.Boundaries, v.String())
	}
	metadataEntry := "import {VERSION} from " + strconv.Quote("./"+primitives) + ";export {VERSION};"
	metadata, err := h.rt.EvalModuleContext(h.ctx, "uiproof-directory-metadata.mjs", metadataEntry)
	if err != nil { return fail(err) }
	version, err := metadata.Get("VERSION")
	if err != nil || !version.IsString() { return fail(fmt.Errorf("actual primitive version missing")) }
	result.Primitives = version.String()
	result.Inputs, err = session.prepareWithReader(reader.read, reader.id, opts.Input, true)
	if err != nil { return fail(err) }
	if opts.Input != nil { result.InputSHA256 = SHA256([]byte(*opts.Input)) }
	evidence := CampaignEvidence{Bound: map[string]BoundReceipt{}}
	started := time.Now()
	cpuStart, err := processCPU()
	if err != nil { return fail(err) }
	good, err := runBaseCases(session, in, names, false, &evidence)
	result.ProofMilliseconds = time.Since(started).Milliseconds()
	result.ProofCPUMilliseconds = cpuElapsed(cpuStart).Milliseconds()
	result.Cases = evidence.Cases
	result.Bound = evidence.Bound
	result.Unexecuted = evidence.Unexecuted
	result.LoadedModules = h.loaded
	if err != nil { return fail(err) }
	result.CoverageComplete = !evidence.RawCatalogIncomplete && evidence.ProjectionError == "" && evidence.Unexecuted != nil
	if !result.CoverageComplete {
		result.CoverageProblem = evidence.ProjectionError
		if result.CoverageProblem == "" { result.CoverageProblem = "actual native coverage incomplete" }
	}
	if len(evidence.Bound) == 0 || len(evidence.Cases) != len(names) {
		return fail(fmt.Errorf("actual proof execution incomplete"))
	}
	for i, actual := range evidence.Cases {
		if actual.Case != names[i] || actual.Reached == nil || actual.Paths < 0 ||
			(actual.Status == "holds" && (actual.Paths == 0 || actual.Violation != nil)) ||
			(actual.Status == "violated" && (actual.Violation == nil || actual.Violation.Because == "" || actual.Violation.Trace == nil)) {
			return fail(fmt.Errorf("actual scenario witness incomplete"))
		}
	}
	if !good {
		// A real violation with its actual witness is a failed proof, even
		// when the early counterexample prevented full coverage projection.
		// Do not claim coverage completeness for that failure.
		result.Status = "violated"
		return result, nil
	}
	if !result.CoverageComplete { return fail(fmt.Errorf("actual proof coverage incomplete")) }
	result.Status = "holds"
	return result, nil
}
