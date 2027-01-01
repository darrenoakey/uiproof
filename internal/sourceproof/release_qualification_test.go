package sourceproof

import (
	"runtime/debug"
	"strings"
	"testing"
)

func validBuildInfoFixture() *debug.BuildInfo {
	info := &debug.BuildInfo{GoVersion: "go1.27.0", Path: "github.com/darrenoakey/uiproof/cmd/uiproof-source", Main: debug.Module{Path: "github.com/darrenoakey/uiproof"}}
	for p, v := range exactReleaseDependencies {
		info.Deps = append(info.Deps, &debug.Module{Path: p, Version: v[0], Sum: v[1]})
	}
	for k, v := range map[string]string{"CGO_ENABLED": "0", "-buildmode": "exe", "-compiler": "gc", "-trimpath": "true", "GOOS": "darwin", "GOARCH": "arm64"} {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: k, Value: v})
	}
	return info
}
func TestReleaseQualificationFailsClosed(t *testing.T) {
	if qualifiedNativeBuild() {
		t.Fatal("development executable certified")
	}
	if err := verifyReleaseBuildInfo(validBuildInfoFixture()); err != nil {
		t.Fatal(err)
	}
	for name, alter := range map[string]func(*debug.BuildInfo){
		"replace":               func(i *debug.BuildInfo) { i.Deps[0].Replace = &debug.Module{Path: "local"} },
		"wrong sum":             func(i *debug.BuildInfo) { i.Deps[0].Sum = "wrong" },
		"missing dependency":    func(i *debug.BuildInfo) { i.Deps = i.Deps[:2] },
		"unexpected dependency": func(i *debug.BuildInfo) { i.Deps = append(i.Deps, &debug.Module{Path: "unexpected"}) },
		"wrong Go":              func(i *debug.BuildInfo) { i.GoVersion = "go1.1" },
	} {
		t.Run(name, func(t *testing.T) {
			i := validBuildInfoFixture()
			alter(i)
			if verifyReleaseBuildInfo(i) == nil {
				t.Fatal("unqualified build accepted")
			}
		})
	}
}
func TestCrossingCompiledFunctionsRefuse(t *testing.T) {
	mk := func(id, start, end int) NativeCoverageRange {
		return NativeCoverageRange{Kind: "function", ScriptID: 1, FunctionID: id, Slot: 0, FunctionStart: start, FunctionEnd: end, Start: start, End: end, Count: 1}
	}
	if _, err := producerCoverageMask("abcdefghijklmno", 15, []NativeCoverageRange{mk(1, 0, 10), mk(2, 5, 15)}); err == nil {
		t.Fatal("crossing functions accepted")
	}
	if _, err := producerCoverageMask("abcdefghijklmno", 15, []NativeCoverageRange{mk(1, 0, 15), mk(2, 5, 10)}); err != nil {
		t.Fatal("actual nested functions refused", err)
	}
	if _, err := producerCoverageMask("abcdefghijklmno", 15, []NativeCoverageRange{mk(1, 0, 10), mk(2, 0, 10)}); err != nil {
		t.Fatal("identical source spans refused", err)
	}
}

func TestQualifiedEnrollmentRefusesMissingNamedFaultsOrManifest(t *testing.T) {
	digest := strings.Repeat("a", 64)
	p := &CommittedProof{pin: pinRecord{NativeQualificationSHA256: digest}, entry: pinProof{Scenarios: []string{"one"}, Faults: []string{"fault"}}}
	if qualifiedEnrollment(p, CampaignOptions{}, digest) {
		t.Fatal("named faults silently omitted")
	}
	if !qualifiedEnrollment(p, CampaignOptions{Mutants: true}, digest) {
		t.Fatal("complete enrolled obligations refused")
	}
	if qualifiedEnrollment(p, CampaignOptions{Mutants: true, Brief: true}, digest) {
		t.Fatal("shortened witness accepted")
	}
	if qualifiedEnrollment(p, CampaignOptions{Mutants: true, DevelopmentPartition: "base"}, digest) {
		t.Fatal("developer partition certified")
	}
	if qualifiedEnrollment(p, CampaignOptions{Mutants: true}, strings.Repeat("b", 64)) {
		t.Fatal("wrong signed manifest accepted")
	}
	if qualifiedEnrollment(p, CampaignOptions{Mutants: true}, "") {
		t.Fatal("empty qualification accepted")
	}
}
