package sourceproof

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DeveloperPartitionOptions deliberately cannot certify a proof. The caller
// has not yet supplied a reviewed signed independent-state partition pin.
type DeveloperPartitionOptions struct {
	PinPath, InputFile, InputSHA256 string
	Workers                         int
}

// RunDevelopmentPartitionedProofFile owns fresh exact same-binary subprocesses,
// their files and cleanup. It never consumes pre-existing or caller-supplied
// section receipts. No section or aggregate may produce a passing verdict.
func RunDevelopmentPartitionedProofFile(ctx context.Context, p *CommittedProof, opts CampaignOptions, dev DeveloperPartitionOptions, out string, stderr io.Writer) (CampaignEvidence, error) {
	return runOwnedPartitionedProofFile(ctx, p, opts, dev, out, stderr, nil)
}

// RunQualifiedPartitionedProofFile is deliberately inactive for development
// binaries. Only the independently verified signed gate can supply the
// actual reviewed partition identity and exact qualified release.
func RunQualifiedPartitionedProofFile(ctx context.Context, p *CommittedProof, opts CampaignOptions, dev DeveloperPartitionOptions, reviewSHA, out string, stderr io.Writer) (CampaignEvidence, error) {
	if !qualifiedCommittedProof(p, opts) {
		return CampaignEvidence{}, ErrNativeUnqualified
	}
	review, err := p.partitionReview(reviewSHA)
	if err != nil {
		return CampaignEvidence{}, err
	}
	return runOwnedPartitionedProofFile(ctx, p, opts, dev, out, stderr, review)
}

func runOwnedPartitionedProofFile(ctx context.Context, p *CommittedProof, opts CampaignOptions, dev DeveloperPartitionOptions, out string, stderr io.Writer, qualified *PartitionReviewPin) (CampaignEvidence, error) {
	if p == nil || !opts.Mutants || opts.DevelopmentPartition != "" || dev.Workers < 1 || dev.Workers > 8 {
		return CampaignEvidence{}, fmt.Errorf("invalid developer parallel options")
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 120*time.Second {
		return CampaignEvidence{}, fmt.Errorf("developer parallel proof requires original 120s maximum deadline")
	}
	engine, engineFiles, err := runningEngineIdentity()
	if err != nil {
		return CampaignEvidence{}, err
	}
	relative, err := filepath.Rel(p.pin.Kit, p.spec)
	if err != nil {
		return CampaignEvidence{}, err
	}
	specFiles, err := proofClosure(p)
	if err != nil {
		return CampaignEvidence{}, err
	}
	initial := Receipt{Schema: "uiproof.source-proof/1", Status: "no verdict", Strict: opts.Strict, Source: ReceiptSource{Commit: p.commit, SourceIdentity: p.source.Identity(), Modules: []SourceIdentity{}}, Proof: ReceiptProof{Spec: filepath.ToSlash(relative), SpecSHA256: p.files[p.spec].SHA256, Vendor: p.pin.Producer, SpecFiles: specFiles, Engine: engine, EngineFiles: engineFiles, Clock: p.entry.Clock}, Cases: []CaseReceipt{}, CoverageIncomplete: true, DevelopmentPartition: "aggregate"}
	writer, err := StartReceipt(out, initial)
	if err != nil {
		return CampaignEvidence{}, err
	}
	started := time.Now()
	var result Receipt
	var evidence CampaignEvidence
	finish := func(reason error) (CampaignEvidence, error) {
		if reason == nil {
			reason = ErrNativeUnqualified
		} else {
			result.Observed = ""
		}
		if result.Schema == "" {
			result = initial
		}
		result.TotalMilliseconds = time.Since(started).Milliseconds()
		if err := writer.Abort(result, reason); err != nil {
			return evidence, errors.Join(reason, err)
		}
		return evidence, reason
	}
	scratch, err := os.MkdirTemp(filepath.Dir(out), ".uiproof-native-partitions-")
	if err != nil {
		return finish(err)
	}
	defer os.RemoveAll(scratch)
	exe, err := os.Executable()
	if err != nil {
		return finish(err)
	}
	// Read the actual spec enrollment order without executing any world.
	in := NativeCaseInput{pinned: p, Strict: opts.Strict}
	session, err := openNativeSession(ctx, in, stderr)
	if err != nil {
		return finish(err)
	}
	in = normalizeNativeInput(in)
	if err = session.host.resolveCommittedSpec(&in); err != nil {
		session.close()
		return finish(err)
	}
	actualCases, caseErr := session.host.spec.Get("cases")
	actualFaults, faultErr := session.host.spec.Get("mutants")
	if err = errors.Join(caseErr, faultErr); err != nil {
		session.close()
		return finish(err)
	}
	caseNames, caseNamesErr := objectNames(actualCases)
	faultNames, faultNamesErr := objectNames(actualFaults)
	session.close()
	if err = errors.Join(caseErr, faultErr, caseNamesErr, faultNamesErr); err != nil {
		return finish(err)
	}
	if !exactNames(caseNames, p.entry.Scenarios) || !exactNames(faultNames, p.entry.Faults) {
		return finish(fmt.Errorf("developer actual enrollment order unavailable"))
	}
	labels := append([]string{"base"}, faultNames...)
	for i := 1; i < len(labels); i++ {
		labels[i] = "fault:" + labels[i]
	}
	type section struct {
		receipt Receipt
		digest  string
		err     error
	}
	sections := make([]section, len(labels))
	jobs := make(chan int)
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var workers sync.WaitGroup
	n := min(dev.Workers, len(labels))
	for i := 0; i < n; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				remaining := time.Until(deadline)
				if remaining <= 0 || workCtx.Err() != nil {
					sections[index].err = context.DeadlineExceeded
					continue
				}
				target := filepath.Join(scratch, strconv.Itoa(index)+".json")
				args := []string{"--repo", p.repo, "--commit", p.commit, "--pin", dev.PinPath, "--pin-sha256", p.pinSHA, "--proof", p.proofName, "--out", target, "--mutants", "--deadline", remaining.String(), "--development-partition", labels[index]}
				if opts.Strict {
					args = append(args, "--strict")
				}
				if opts.Brief {
					args = append(args, "--brief")
				}
				if dev.InputFile != "" {
					args = append(args, "--input", dev.InputFile, "--input-sha256", dev.InputSHA256)
				}
				child := exec.CommandContext(workCtx, exe, args...)
				// The child remains in the ordinary signed gate's process group and
				// inherits its runtime sandbox. Each deadline is absolute, not renewed.
				// Avoid child output growth; the exact newly-owned receipt is evidence.
				child.Stdout = io.Discard
				child.Stderr = io.Discard
				runErr := child.Run()
				var exit *exec.ExitError
				if !errors.As(runErr, &exit) || exit.ExitCode() != 2 || workCtx.Err() != nil {
					sections[index].err = fmt.Errorf("developer section %d failed: %w", index, runErr)
					cancel()
					continue
				}
				body, readErr := os.ReadFile(target)
				if readErr != nil {
					sections[index].err = readErr
					cancel()
					continue
				}
				sections[index].digest = SHA256(body)
				if err := json.Unmarshal(body, &sections[index].receipt); err != nil {
					sections[index].err = err
					cancel()
				}
			}
		}()
	}
	for i := range labels {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	if ctx.Err() != nil {
		return finish(ctx.Err())
	}
	for _, s := range sections {
		if s.err != nil {
			return finish(s.err)
		}
	}
	receipts := make([]Receipt, len(sections))
	for i, s := range sections {
		receipts[i] = s.receipt
	}
	result, err = combineDeveloperPartitions(initial, receipts, caseNames, faultNames)
	if err != nil {
		return finish(err)
	}
	if result.InputSHA256 != dev.InputSHA256 {
		return finish(fmt.Errorf("developer aggregate prepare input digest differs"))
	}
	allowed, err := executionModules(p)
	if err != nil {
		return finish(err)
	}
	for file, digest := range result.Proof.EngineFiles {
		if file == "native-verifier" {
			continue
		}
		if !strings.HasPrefix(file, "loaded:") {
			return finish(fmt.Errorf("unexpected developer engine identity"))
		}
		relative := strings.TrimPrefix(file, "loaded:")
		module, ok := allowed[path.Clean(path.Join(p.pin.Kit, relative))]
		if !ok || module.SHA256 != digest {
			return finish(fmt.Errorf("developer loaded module identity differs"))
		}
	}
	for relative, digest := range result.Proof.SpecFiles {
		if result.Proof.EngineFiles["loaded:"+relative] != digest {
			return finish(fmt.Errorf("developer actual spec closure incomplete"))
		}
	}
	evidence = CampaignEvidence{Cases: result.Cases, Mutants: result.Mutants, Bound: result.Bound, Unexecuted: result.Unexecuted, Modules: result.Source.Modules, Boundaries: result.Boundaries, SpecFiles: result.Proof.SpecFiles, Primitives: result.Proof.Primitives, Observed: result.Observed, CoverageIncomplete: true, RawCatalogIncomplete: result.RawCatalogIncomplete, ProofMilliseconds: result.ProofMilliseconds, ProofCPUMilliseconds: result.ProofCPUMilliseconds}
	if qualified != nil {
		if !qualifiedCommittedProof(p, opts) {
			return finish(ErrNativeUnqualified)
		}
		if err = qualified.matchesReceipt(result); err != nil {
			return finish(err)
		}
		if result.Problem != ErrNativeUnqualified.Error() {
			return finish(fmt.Errorf("unexpected developer section guard"))
		}
		result.Problem = ""
		result.DevelopmentPartition = ""
		result.CoverageIncomplete = false
		result.Proof.QualificationSHA256 = releaseQualificationSHA256
		result.Proof.PartitionReviewSHA256 = qualified.ReviewSHA256
		result.Proof.PartitionSectionSHA256 = map[string]string{}
		for i, section := range sections {
			result.Proof.PartitionSectionSHA256[labels[i]] = section.digest
		}
		result.TotalMilliseconds = time.Since(started).Milliseconds()
		status, err := writer.Finish(result, Enrollment{Cases: caseNames, Mutants: faultNames, QualificationSHA256: releaseQualificationSHA256, PartitionReviewSHA256: qualified.ReviewSHA256})
		evidence.Observed = status
		evidence.CoverageIncomplete = err != nil
		return evidence, err
	}
	fmt.Fprintf(stderr, "native exact developer sections: %d, no signed verdict\n", len(receipts))
	return finish(nil)
}

func combineDeveloperPartitions(initial Receipt, sections []Receipt, cases, faults []string) (Receipt, error) {
	if len(sections) != len(faults)+1 || len(cases) == 0 {
		return Receipt{}, fmt.Errorf("developer section enrollment missing")
	}
	base := sections[0]
	if base.Proof.Primitives == "" || base.DevelopmentPartition != "base" || len(base.Mutants) != 0 || base.RawCatalogIncomplete || base.CoverageProjectionError != "" || base.Unexecuted == nil || len(base.Bound) == 0 {
		return Receipt{}, fmt.Errorf("developer base coverage/identity incomplete")
	}
	names := make([]string, len(base.Cases))
	good := true
	for i, c := range base.Cases {
		names[i] = c.Case
		if c.Paths < 0 || (c.Status == "holds" && c.Paths == 0) || c.Reached == nil || (c.Status == "holds") != (c.Violation == nil) || (c.Status != "holds" && c.Status != "violated") || (c.Violation != nil && (c.Violation.Because == "" || c.Violation.Trace == nil)) {
			return Receipt{}, fmt.Errorf("developer base case evidence incomplete")
		}
		good = good && c.Status == "holds"
	}
	if !reflect.DeepEqual(names, cases) {
		return Receipt{}, fmt.Errorf("developer base case enrollment differs")
	}
	baseObserved := "violated"
	if good {
		baseObserved = "holds"
	}
	if base.Observed != baseObserved {
		return Receipt{}, fmt.Errorf("developer base status inconsistent")
	}
	// Validate every identity against the parent and every other exact section.
	// Only actual newly-owned outputs may reach this function in the CLI.
	for i, s := range sections {
		if s.Schema != initial.Schema || s.Status != "no verdict" || s.Problem != ErrNativeUnqualified.Error() || !s.CoverageIncomplete || s.RawCatalogIncomplete || s.CoverageProjectionError != "" || s.Strict != initial.Strict || s.Source.Commit != initial.Source.Commit || s.Source.SourceIdentity != initial.Source.SourceIdentity || s.Proof.Engine != initial.Proof.Engine || s.Proof.EngineFiles["native-verifier"] != initial.Proof.Engine.SHA256 || s.Proof.Spec != initial.Proof.Spec || s.Proof.SpecSHA256 != initial.Proof.SpecSHA256 || s.Proof.Vendor != initial.Proof.Vendor || !reflect.DeepEqual(s.Proof.Clock, initial.Proof.Clock) || !reflect.DeepEqual(s.Proof.SpecFiles, initial.Proof.SpecFiles) || !reflect.DeepEqual(s.Proof, base.Proof) || !reflect.DeepEqual(s.Source, base.Source) || !reflect.DeepEqual(s.Boundaries, base.Boundaries) || !reflect.DeepEqual(s.Inputs, base.Inputs) || s.InputSHA256 != base.InputSHA256 {
			return Receipt{}, fmt.Errorf("developer section %d exact identity differs", i)
		}
		if i == 0 {
			continue
		}
		want := faults[i-1]
		if s.DevelopmentPartition != "fault:"+want || len(s.Cases) != 0 || len(s.Mutants) != 1 || s.Mutants[0].Name != want || len(s.Bound) != 0 || s.Unexecuted != nil {
			return Receipt{}, fmt.Errorf("developer fault section %d enrollment differs", i)
		}
		m := s.Mutants[0]
		if m.Refused != (m.By != nil) || (m.By != nil && (!contains(cases, m.By.Case) || m.By.Because == "" || m.By.Trace == nil)) {
			return Receipt{}, fmt.Errorf("developer fault section %d witness incomplete", i)
		}
		observed := "violated"
		if m.Refused {
			observed = "holds"
		}
		if s.Observed != observed {
			return Receipt{}, fmt.Errorf("developer fault section %d result inconsistent", i)
		}
		good = good && m.Refused
		base.Mutants = append(base.Mutants, m)
	}
	base.DevelopmentPartition = "aggregate"
	base.Observed = "violated"
	if good {
		base.Observed = "holds"
	}
	// Always no verdict; final signed release requires independent reviewed
	// partition pin admission and actual coverage qualification.
	return base, nil
}
