package sourceproof

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// CampaignEvidence is complete observed source execution, not a signed
// proof verdict. Native engine qualification is still explicitly pending.
type CampaignEvidence struct {
	Cases                []CaseReceipt           `json:"cases"`
	Mutants              []MutantReceipt         `json:"mutants,omitempty"`
	Bound                map[string]BoundReceipt `json:"bound"`
	Unexecuted           []string                `json:"unexecuted"`
	Inputs               json.RawMessage         `json:"inputs,omitempty"`
	InputSHA256          string                  `json:"input_sha256,omitempty"`
	Modules              []SourceIdentity        `json:"modules"`
	Boundaries           []string                `json:"boundaries"`
	SpecFiles            map[string]string       `json:"spec_files_sha256"`
	LoadedFiles          map[string]string       `json:"loaded_files_sha256"`
	Primitives           string                  `json:"primitives"`
	Observed             string                  `json:"observed"`
	RawCatalogIncomplete bool                    `json:"raw_catalog_incomplete"`
	CoverageIncomplete   bool                    `json:"coverage_incomplete"`
	ProjectionError      string                  `json:"coverage_projection_error,omitempty"`
	ProofMilliseconds    int64                   `json:"proof_milliseconds"`
	ProofCPUMilliseconds int64                   `json:"proof_cpu_milliseconds"`
}

// RunCommittedCampaign retains one actual spec module namespace across
// all base cases and mutants, like producer prove.mjs. Each case still
// creates a new real Program/realm. No earlier base results are reused.
func RunCommittedCampaign(ctx context.Context, p *CommittedProof, strict, brief, mutants bool, input *string, stderr io.Writer) (CampaignEvidence, error) {
	return runCommittedCampaign(ctx, p, strict, brief, mutants, input, stderr, "")
}

// An explicit development partition never issues a verdict. It executes the
// same bound inputs, constructor validation and original scenario order.
// Only separately reviewed stateless specifications may be combined across
// fresh module namespaces.
func runCommittedCampaign(ctx context.Context, p *CommittedProof, strict, brief, mutants bool, input *string, stderr io.Writer, partition string) (CampaignEvidence, error) {
	if p == nil {
		return CampaignEvidence{}, fmt.Errorf("missing committed proof")
	}
	in := NativeCaseInput{pinned: p, Strict: strict}
	session, err := openNativeSession(ctx, in, stderr)
	if err != nil {
		return CampaignEvidence{}, err
	}
	defer session.close()
	h := session.host
	in = normalizeNativeInput(in)
	if err = h.resolveCommittedSpec(&in); err != nil {
		return CampaignEvidence{}, err
	}
	if err = h.checkSourceInputs(in); err != nil {
		return CampaignEvidence{}, err
	}
	cases, err := h.spec.Get("cases")
	if err != nil {
		return CampaignEvidence{}, err
	}
	caseNames, err := objectNames(cases)
	if err != nil {
		return CampaignEvidence{}, err
	}
	faults, err := h.spec.Get("mutants")
	if err != nil {
		return CampaignEvidence{}, err
	}
	faultNames, err := objectNames(faults)
	if err != nil {
		return CampaignEvidence{}, err
	}
	if partition != "" && !mutants {
		return CampaignEvidence{}, fmt.Errorf("development partition requires named fault validation")
	}
	if partition != "" && partition != "base" && (!strings.HasPrefix(partition, "fault:") || !contains(faultNames, strings.TrimPrefix(partition, "fault:"))) {
		return CampaignEvidence{}, fmt.Errorf("unknown development fault partition")
	}
	// Before any scenario time is spent, validate every selected mutant
	// with both the producer Program ctor and independent Go source cut.
	var actual []actualMutant
	if mutants {
		for _, name := range faultNames {
			m, err := h.actualMutant(name)
			if err != nil {
				return CampaignEvidence{}, err
			}
			if _, err = NewBindings(in.Source, in.Modules, &m.edit); err != nil {
				return CampaignEvidence{}, err
			}
			modules := map[string]any{}
			for name, module := range in.Modules {
				modules[name] = jsSource(module)
			}
			_, err = session.ctor.New(jsSource(in.Source), map[string]any{"name": m.edit.Name, "in": m.edit.In, "edits": m.edit.Edits}, modules)
			if err != nil {
				return CampaignEvidence{}, err
			}
			if partition == "" || partition == "fault:"+name {
				actual = append(actual, m)
			}
		}
	}
	e := CampaignEvidence{Bound: map[string]BoundReceipt{}, Modules: []SourceIdentity{}, Boundaries: []string{}, CoverageIncomplete: true}
	e.SpecFiles, err = proofClosure(p)
	if err != nil {
		return CampaignEvidence{}, err
	}
	metadata, err := h.rt.EvalModuleContext(h.ctx, "uiproof-native-metadata.mjs", `import {VERSION} from "`+"./"+path.Join(p.pin.Kit, "primitives.mjs")+`";export {VERSION};`)
	if err != nil {
		return CampaignEvidence{}, err
	}
	version, err := metadata.Get("VERSION")
	if err != nil || !version.IsString() {
		return CampaignEvidence{}, fmt.Errorf("actual primitive version absent")
	}
	e.Primitives = version.String()
	declaredModules, err := h.spec.Get("modules")
	if err != nil {
		return CampaignEvidence{}, err
	}
	for _, name := range declaredModules.Keys() {
		e.Modules = append(e.Modules, in.Modules[name].Identity())
	}
	boundaries, err := h.spec.Get("boundaries")
	if err != nil || !boundaries.IsArray() {
		return CampaignEvidence{}, fmt.Errorf("actual boundaries absent")
	}
	for i := 0; i < boundaries.Len(); i++ {
		v, err := boundaries.Index(i)
		if err != nil || !v.IsString() {
			return CampaignEvidence{}, fmt.Errorf("actual boundary invalid")
		}
		e.Boundaries = append(e.Boundaries, v.String())
	}
	e.Inputs, err = session.prepare(p, input)
	if err != nil {
		return CampaignEvidence{}, err
	}
	if input != nil {
		e.InputSHA256 = SHA256([]byte(*input))
	}
	started := time.Now()
	cpuStart, err := processCPU()
	if err != nil {
		return e, err
	}
	good := true
	if partition == "" || partition == "base" {
		good, err = runBaseCases(session, in, caseNames, brief, &e)
		if err != nil {
			return e, err
		}
	}
	e.ProofMilliseconds = time.Since(started).Milliseconds()
	e.ProofCPUMilliseconds = cpuElapsed(cpuStart).Milliseconds()
	for _, m := range actual {
		result := MutantReceipt{Name: m.edit.Name}
		for _, name := range caseNames {
			if m.hasCases && !contains(m.cases, name) {
				continue
			}
			one := in
			one.Case, one.mutantName = name, m.edit.Name
			one.skipCoverage = true
			r, _, _, err := timedCase(session, one, brief)
			if err != nil {
				return e, err
			}
			if r.MutationRefused {
				result.Refused = true
				result.By = &MutantViolation{Case: name, Violation: *r.Search.Violation}
				break
			}
		}
		e.Mutants = append(e.Mutants, result)
		good = good && result.Refused
	}
	e.Observed = "holds"
	if !good {
		e.Observed = "violated"
	}
	// Never certify developer evidence before complete independent
	// producer coverage/runtime qualification and signed checker release.
	e.CoverageIncomplete = true
	e.LoadedFiles = h.loaded
	return e, nil
}

// runBaseCases is the shared actual positive execution and coverage projection.
// It knows neither committed input provenance nor deliberate fault campaigns.
func runBaseCases(session *nativeSession, in NativeCaseInput, caseNames []string, brief bool, e *CampaignEvidence) (bool, error) {
	h := session.host
	merged := newNativeCoverage()
	units := map[string]BoundUnit{}
	good := true
	for _, name := range caseNames {
		one := in
		one.Case = name
		r, startCPU, start, err := timedCase(session, one, brief)
		if err != nil {
			return false, err
		}
		e.RawCatalogIncomplete = e.RawCatalogIncomplete || r.RawCatalogIncomplete
		status := "holds"
		if r.Search.Violation != nil {
			status = "violated"
			good = false
		}
		e.Cases = append(e.Cases, CaseReceipt{Case: name, Status: status, SearchResult: r.Search, Reached: r.Reached, Milliseconds: time.Since(start).Milliseconds(), CPUMilliseconds: cpuElapsed(startCPU).Milliseconds()})
		for k, b := range r.Bound {
			if previous, ok := e.Bound[k]; ok && previous != b {
				return false, fmt.Errorf("bound identity changed across base scenarios")
			}
			e.Bound[k] = b
		}
		for k, u := range r.units {
			if previous, ok := units[k]; ok && previous != u {
				return false, fmt.Errorf("bound bytes changed across base scenarios")
			}
			units[k] = u
		}
		for k, text := range r.coverageText {
			if previous, ok := merged.text[k]; ok && previous != text {
				return false, fmt.Errorf("coverage script changed between base scenarios")
			}
			merged.text[k] = text
		}
		for _, r := range r.Coverage {
			k := spanKey{r.File, r.Kind, r.ScriptID, r.FunctionID, r.Slot, r.FunctionStart, r.FunctionEnd, r.Start, r.End}
			if ^uint64(0)-merged.events[k] < r.Count {
				return false, fmt.Errorf("actual coverage counter overflow")
			}
			merged.events[k] += r.Count
		}
	}
	// Producer takes coverage after all base cases, before any mutant.
	var ranges []NativeCoverageRange
	for k, count := range merged.events {
		ranges = append(ranges, NativeCoverageRange{File: k.File, Kind: k.Kind, ScriptID: k.ScriptID, FunctionID: k.FunctionID, Slot: k.Slot, FunctionStart: k.FunctionStart, FunctionEnd: k.FunctionEnd, Start: k.Start, End: k.End, Count: count})
	}
	subjects, err := h.subjectNames()
	if err != nil {
		return false, err
	}
	e.Unexecuted, err = projectCoverage(merged, ranges, units, subjects)
	if err != nil {
		e.ProjectionError = err.Error()
	}
	return good, nil
}

func timedCase(s *nativeSession, in NativeCaseInput, brief bool) (NativeEvidence, time.Duration, time.Time, error) {
	start := time.Now()
	cpu, err := processCPU()
	if err != nil {
		return NativeEvidence{}, 0, start, err
	}
	in.Limits = SearchLimits{MaxPaths: 200000, Any: brief, Late: func() bool {
		used, err := processCPU()
		return err != nil || used-cpu > 120*time.Second || time.Since(start) > 1200*time.Second || s.host.ctx.Err() != nil
	}}
	r, err := s.runCase(in)
	return r, cpu, start, err
}

func processCPU() (time.Duration, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	toDuration := func(tv syscall.Timeval) time.Duration {
		return time.Duration(tv.Sec)*time.Second + time.Duration(tv.Usec)*time.Microsecond
	}
	return toDuration(usage.Utime) + toDuration(usage.Stime), nil
}
func cpuElapsed(start time.Duration) time.Duration {
	now, err := processCPU()
	if err != nil {
		return 0
	}
	return now - start
}

func (s *nativeSession) prepare(p *CommittedProof, input *string) (json.RawMessage, error) {
	read := func(file string) (Source, error) { return regularSource(s.host.ctx, p.repo, p.commit, file) }
	id := func(file string) (string, error) { return ObjectID(s.host.ctx, p.repo, p.commit, file) }
	return s.prepareWithReader(read, id, input, false)
}

// prepareWithReader runs the actual proof's prepare function with the selected
// input reader; the case engine itself does not need to know its provenance.
func (s *nativeSession) prepareWithReader(read func(string) (Source, error), id func(string) (string, error), input *string, directory bool) (json.RawMessage, error) {
	h := s.host
	prepare, err := h.spec.Get("prepare")
	if err != nil {
		return nil, err
	}
	if prepare.IsUndefined() {
		return nil, nil
	}
	if !prepare.IsFunction() {
		return nil, fmt.Errorf("actual proof prepare is not callable")
	}
	args := h.rt.NewObject()
	if err = args.Set("read", func(file string) (map[string]any, error) {
		source, err := read(file)
		if err != nil {
			return nil, err
		}
		return jsSourceForInput(source, directory), nil
	}); err != nil {
		return nil, err
	}
	if err = args.Set("id", id); err != nil {
		return nil, err
	}
	if input != nil {
		if err = args.Set("input", *input); err != nil {
			return nil, err
		}
	} else {
		undefined, err := h.rt.Eval("undefined")
		if err != nil {
			return nil, err
		}
		if err = args.Set("input", undefined); err != nil {
			return nil, err
		}
	}
	result, err := prepare.CallContext(h.ctx, args)
	if err != nil {
		return nil, err
	}
	stringify, err := h.rt.Eval("(value)=>JSON.stringify(value)")
	if err != nil {
		return nil, err
	}
	encoded, err := stringify.CallContext(h.ctx, result)
	if err != nil {
		return nil, err
	}
	if encoded.IsUndefined() {
		return nil, nil
	}
	if !encoded.IsString() {
		return nil, fmt.Errorf("prepare result not JSON")
	}
	raw := json.RawMessage(encoded.String())
	if !json.Valid(raw) {
		return nil, fmt.Errorf("prepare result malformed")
	}
	return raw, nil
}

// The existing producer's vendor closure is intentionally its exact static
// ESM import/export expression. This computes the same digest map from
// immutable verified texts; the actual loader has an independent allowlist.
var sourceImport = regexp.MustCompile(`(?m)^(?:import|export)\b[^"\n]* from "(\.[^"]+)";$`)

func proofClosure(p *CommittedProof) (map[string]string, error) {
	return moduleClosure(p, p.spec)
}

// Execution admits only the exact reported spec closure plus the explicit
// producer host dependencies. A dynamic/off-format import may never ride the
// wider vendor bundle without an independently recorded closure digest.
func executionModules(p *CommittedProof) (map[string]PinnedModule, error) {
	m, err := moduleClosure(p, p.spec, p.binder, path.Join(p.pin.Kit, "primitives.mjs"))
	if err != nil {
		return nil, err
	}
	out := make(map[string]PinnedModule, len(m))
	for relative, digest := range m {
		file := path.Clean(path.Join(p.pin.Kit, relative))
		module, ok := p.files[file]
		if !ok || module.SHA256 != digest {
			return nil, fmt.Errorf("execution closure identity mismatch %q", relative)
		}
		out[file] = module
	}
	return out, nil
}

func moduleClosure(p *CommittedProof, roots ...string) (map[string]string, error) {
	seen := map[string]bool{}
	out := map[string]string{}
	var walk func(string) error
	walk = func(file string) error {
		if seen[file] {
			return nil
		}
		seen[file] = true
		module, ok := p.files[file]
		if !ok {
			return fmt.Errorf("unverified spec closure member %q", file)
		}
		relative, err := filepath.Rel(p.pin.Kit, file)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(relative)] = module.SHA256
		for _, match := range sourceImport.FindAllStringSubmatch(module.Text, -1) {
			if err := walk(path.Clean(path.Join(path.Dir(file), match[1]))); err != nil {
				return err
			}
		}
		return nil
	}
	for _, root := range roots {
		if err := walk(root); err != nil {
			return nil, err
		}
	}
	return out, nil
}
