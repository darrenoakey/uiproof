package sourceproof

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

var ErrNativeUnqualified = errors.New("native source execution is developer evidence until the complete producer qualification and signed checker release pass")

type CampaignOptions struct {
	Strict, Brief, Mutants bool
	Input                  *string
	DevelopmentPartition   string
}

func runningEngineIdentity() (EngineIdentity, map[string]string, error) {
	executable, err := os.Executable()
	if err != nil {
		return EngineIdentity{}, nil, err
	}
	body, err := os.ReadFile(executable)
	if err != nil {
		return EngineIdentity{}, nil, err
	}
	sha := SHA256(body)
	// This identifies the actual development executable, not a signed
	// provenance claim. The final release must replace local Go module
	// replacements with the independently reviewed exact engine revision.
	revision := "local native development"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/darrenoakey/uiproof-quickjs" {
				revision = dep.Version
				if dep.Replace != nil {
					revision += " (local replacement)"
				}
			}
		}
	}
	name := "pure-Go native source verifier (development)"
	if qualifiedNativeBuild() {
		name = "pure-Go native committed-source verifier"
	}
	return EngineIdentity{Name: name, Revision: revision, SHA256: sha}, map[string]string{"native-verifier": sha}, nil
}

// RunCommittedProofFile is the standalone native evidence entry point used
// by the CLI. Its initial output is no verdict; incomplete qualification
// cannot accidentally create a green source-proof receipt.
func RunCommittedProofFile(ctx context.Context, p *CommittedProof, opts CampaignOptions, out string, stderr io.Writer) (CampaignEvidence, error) {
	if p == nil {
		return CampaignEvidence{}, fmt.Errorf("missing committed proof")
	}
	engine, engineFiles, err := runningEngineIdentity()
	if err != nil {
		return CampaignEvidence{}, err
	}
	relative, err := filepath.Rel(p.pin.Kit, p.spec)
	if err != nil {
		return CampaignEvidence{}, err
	}
	relative = filepath.ToSlash(relative)
	specFiles, err := proofClosure(p)
	if err != nil {
		return CampaignEvidence{}, err
	}
	receipt := Receipt{Schema: "uiproof.source-proof/1", Status: "no verdict", Strict: opts.Strict,
		Source: ReceiptSource{Commit: p.commit, SourceIdentity: p.source.Identity(), Modules: []SourceIdentity{}},
		Proof:  ReceiptProof{Spec: relative, SpecSHA256: p.files[p.spec].SHA256, Vendor: p.pin.Producer, SpecFiles: specFiles, Engine: engine, EngineFiles: engineFiles, Clock: p.entry.Clock},
		Cases:  []CaseReceipt{}, CoverageIncomplete: true, DevelopmentPartition: opts.DevelopmentPartition}
	writer, err := StartReceipt(out, receipt)
	if err != nil {
		return CampaignEvidence{}, err
	}
	started := time.Now()
	evidence, runErr := runCommittedCampaign(ctx, p, opts.Strict, opts.Brief, opts.Mutants, opts.Input, stderr, opts.DevelopmentPartition)
	receipt.Cases = evidence.Cases
	receipt.Mutants = evidence.Mutants
	receipt.Bound = evidence.Bound
	receipt.Unexecuted = evidence.Unexecuted
	receipt.Inputs = evidence.Inputs
	receipt.InputSHA256 = evidence.InputSHA256
	receipt.Source.Modules = evidence.Modules
	receipt.Boundaries = evidence.Boundaries
	receipt.Proof.Primitives = evidence.Primitives
	for file, digest := range evidence.LoadedFiles {
		relative, err := filepath.Rel(p.pin.Kit, file)
		if err != nil {
			runErr = errors.Join(runErr, err)
			continue
		}
		receipt.Proof.EngineFiles["loaded:"+filepath.ToSlash(relative)] = digest
	}
	receipt.ProofMilliseconds = evidence.ProofMilliseconds
	receipt.ProofCPUMilliseconds = evidence.ProofCPUMilliseconds
	receipt.TotalMilliseconds = time.Since(started).Milliseconds()
	receipt.Observed = evidence.Observed
	receipt.CoverageProjectionError = evidence.ProjectionError
	receipt.RawCatalogIncomplete = evidence.RawCatalogIncomplete
	receipt.CoverageIncomplete = true
	if runErr == nil && qualifiedCommittedProof(p, opts) {
		if deadline, ok := ctx.Deadline(); !ok || deadline.Sub(started) > 120*time.Second {
			runErr = fmt.Errorf("qualified proof requires original 120-second maximum")
		}
		if runErr == nil {
			if evidence.RawCatalogIncomplete || evidence.ProjectionError != "" {
				runErr = fmt.Errorf("actual native coverage incomplete")
			} else {
				receipt.CoverageIncomplete = false
				receipt.Proof.QualificationSHA256 = releaseQualificationSHA256
				expected := Enrollment{Cases: p.entry.Scenarios, QualificationSHA256: releaseQualificationSHA256}
				if opts.Mutants {
					expected.Mutants = p.entry.Faults
				}
				status, err := writer.Finish(receipt, expected)
				evidence.Observed = status
				evidence.CoverageIncomplete = err != nil
				return evidence, err
			}
		}
	}
	if runErr == nil {
		runErr = ErrNativeUnqualified
	}
	if err := writer.Abort(receipt, runErr); err != nil {
		return evidence, errors.Join(runErr, err)
	}
	return evidence, runErr
}
