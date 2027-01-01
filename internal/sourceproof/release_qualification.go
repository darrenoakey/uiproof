package sourceproof

import (
	"fmt"
	"runtime/debug"
)

// Deliberately empty in every developer candidate. Only a separately reviewed
// signed release may replace this exact source constant, with the digest of
// the actual complete producer qualification manifest. There is no CLI or
// environment switch to enable certification.
const releaseQualificationSHA256 = ""

var exactReleaseDependencies = map[string][2]string{
	"github.com/darrenoakey/uiproof-quickjs": {"v0.1.0-uiproof.1", "h1:ckaApKIWDtkeK5ceBlKKLMTEB/ZpAMn4g9bB/ErogZY="},
	"github.com/go-quickjs/go-intl":          {"v0.11.0", "h1:hp5nZFeAC9P7J0cfYZTGxrYcj1jq80N/vAdfVTUFuf0="},
	"golang.org/x/sys":                       {"v0.41.0", "h1:Ivj+2Cp/ylzLiEU89QhWblYnOE9zerudt9Ftecq2C6k="},
}

func qualifiedNativeBuild() bool {
	if !sha256ID.MatchString(releaseQualificationSHA256) {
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
	return p != nil && sha256ID.MatchString(digest) && p.pin.NativeQualificationSHA256 == digest && opts.DevelopmentPartition == "" && !opts.Brief && (len(p.entry.Faults) == 0 || opts.Mutants)
}
func verifyReleaseBuildInfo(info *debug.BuildInfo) error {
	if info == nil || info.GoVersion != "go1.27.0" || info.Path != "github.com/darrenoakey/uiproof/cmd/uiproof-source" || info.Main.Path != "github.com/darrenoakey/uiproof" || info.Main.Replace != nil {
		return fmt.Errorf("wrong qualified Go executable identity")
	}
	if len(info.Deps) != len(exactReleaseDependencies) {
		return fmt.Errorf("qualified module count differs")
	}
	seen := map[string]bool{}
	for _, dep := range info.Deps {
		want, ok := exactReleaseDependencies[dep.Path]
		if !ok || seen[dep.Path] || dep.Replace != nil || dep.Version != want[0] || dep.Sum != want[1] {
			return fmt.Errorf("qualified module identity differs")
		}
		seen[dep.Path] = true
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
	return nil
}
