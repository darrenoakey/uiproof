package sourceproof

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime/debug"
)

// Deliberately empty in every developer candidate. Only a separately reviewed
// signed release may replace this exact source constant, with the digest of
// the actual complete producer qualification manifest. There is no CLI or
// environment switch to enable certification.
const releaseQualificationSHA256 = "39d28d728a951051d171292497c4ee19ad0610d5762eed541d9d34aaa299d900"

//go:embed release_qualification_manifest.json
var embeddedReleaseQualification []byte

type qualificationManifest struct {
	Schema              string `json:"schema"`
	Scope               string `json:"scope"`
	SemanticSourceTree  string `json:"semantic_source_tree"`
	EngineModule        string `json:"engine_module"`
	EngineVersion       string `json:"engine_version"`
	EngineModuleSHA     string `json:"engine_module_sum"`
	ProducerTests       int    `json:"public_producer_tests"`
	NativeTests         int    `json:"public_native_tests"`
	ProducerEvidenceSHA string `json:"producer_evidence_sha256"`
	NativeEvidenceSHA   string `json:"native_evidence_sha256"`
}

func verifyQualificationManifest(body []byte, digest string) error {
	if !sha256ID.MatchString(digest) || SHA256(body) != digest {
		return fmt.Errorf("qualification manifest digest differs")
	}
	var m qualificationManifest
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	if m.Schema != "uiproof.native-qualification/1" || m.Scope != "committed-source-only" || !objectID.MatchString(m.SemanticSourceTree) || m.EngineModule != "github.com/darrenoakey/uiproof-quickjs" || m.EngineVersion != exactReleaseDependencies[m.EngineModule][0] || m.EngineModuleSHA != exactReleaseDependencies[m.EngineModule][1] || m.ProducerTests <= 0 || m.NativeTests <= 0 || !sha256ID.MatchString(m.ProducerEvidenceSHA) || !sha256ID.MatchString(m.NativeEvidenceSHA) {
		return fmt.Errorf("qualification manifest identity incomplete")
	}
	return nil
}

var exactReleaseDependencies = map[string][2]string{
	"github.com/darrenoakey/uiproof-quickjs": {"v0.1.0-uiproof.1", "h1:ckaApKIWDtkeK5ceBlKKLMTEB/ZpAMn4g9bB/ErogZY="},
	"github.com/go-quickjs/go-intl":          {"v0.11.0", "h1:hp5nZFeAC9P7J0cfYZTGxrYcj1jq80N/vAdfVTUFuf0="},
	"golang.org/x/sys":                       {"v0.41.0", "h1:Ivj+2Cp/ylzLiEU89QhWblYnOE9zerudt9Ftecq2C6k="},
}

func qualifiedNativeBuild() bool {
	if verifyQualificationManifest(embeddedReleaseQualification, releaseQualificationSHA256) != nil {
		return false
	}
	info, ok := debug.ReadBuildInfo()
	return ok && verifyReleaseBuildInfo(info) == nil
}

// The signed consumer gate must independently bind this qualification
// manifest and exact binary to the accepted candidate pin. A qualified
// build alone does not admit arbitrary or shortened consumer obligations.
func qualifiedCommittedProof(p *CommittedProof, opts CampaignOptions) bool {
	return qualifiedNativeBuild() && qualifiedEnrollment(p, opts, releaseQualificationSHA256)
}
func qualifiedEnrollment(p *CommittedProof, opts CampaignOptions, digest string) bool {
	return p != nil && sha256ID.MatchString(digest) && p.pin.NativeQualificationSHA256 == digest && opts.DevelopmentPartition == "" && !opts.Brief && opts.Strict == p.entry.Strict && (len(p.entry.Faults) == 0 || opts.Mutants)
}
func verifyReleaseBuildInfo(info *debug.BuildInfo) error {
	if info == nil || info.GoVersion != "go1.27.0" || info.Path != "github.com/darrenoakey/uiproof/cmd/uiproof-source" || info.Main.Path != "github.com/darrenoakey/uiproof" || info.Main.Replace != nil {
		return fmt.Errorf("wrong qualified Go executable identity")
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		if _, ok := settings[s.Key]; ok {
			return fmt.Errorf("duplicate build setting")
		}
		settings[s.Key] = s.Value
	}
	for k, v := range map[string]string{"CGO_ENABLED": "0", "-buildmode": "exe", "-compiler": "gc", "-trimpath": "true"} {
		if settings[k] != v {
			return fmt.Errorf("qualified build setting differs")
		}
	}
	if settings["GOOS"] != "linux" && settings["GOOS"] != "darwin" {
		return fmt.Errorf("unqualified target OS")
	}
	if settings["GOARCH"] != "amd64" && settings["GOARCH"] != "arm64" {
		return fmt.Errorf("unqualified target architecture")
	}
	// Actual CGO-disabled amd64 artifacts link x/sys on Darwin and Linux;
	// the arm64 artifacts on both systems do not. Require the exact
	// architecture-dependent set, never a generic optional dependency.
	wantCount := len(exactReleaseDependencies)
	if settings["GOARCH"] == "arm64" {
		wantCount--
	}
	if len(info.Deps) != wantCount {
		return fmt.Errorf("qualified module count differs")
	}
	seen := map[string]bool{}
	for _, dep := range info.Deps {
		if dep == nil {
			return fmt.Errorf("qualified module identity absent")
		}
		want, ok := exactReleaseDependencies[dep.Path]
		if !ok || (settings["GOARCH"] == "arm64" && dep.Path == "golang.org/x/sys") || seen[dep.Path] || dep.Replace != nil || dep.Version != want[0] || dep.Sum != want[1] {
			return fmt.Errorf("qualified module identity differs")
		}
		seen[dep.Path] = true
	}
	return nil
}
