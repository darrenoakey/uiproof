package sourceproof

import (
	"runtime/debug"
	"strings"
	"testing"
)

func validBuildInfoFixtureFor(goos, goarch string) *debug.BuildInfo {
	info := &debug.BuildInfo{GoVersion: "go1.27.0", Path: "github.com/darrenoakey/uiproof/cmd/uiproof-source", Main: debug.Module{Path: "github.com/darrenoakey/uiproof"}}
	// Use the actual qualified module identities, with explicit independent
	// platform membership. Do not derive the fixture count from the guard.
	info.Deps = []*debug.Module{
		{Path: "github.com/darrenoakey/uiproof-quickjs", Version: "v0.1.0-uiproof.2", Sum: "h1:0BNYwlRVBsdKGKIPDQ6jJH/RYzgZn8Ru8npab0In2Ig="},
		{Path: "github.com/go-quickjs/go-intl", Version: "v0.11.0", Sum: "h1:hp5nZFeAC9P7J0cfYZTGxrYcj1jq80N/vAdfVTUFuf0="},
	}
	if goarch == "amd64" {
		info.Deps = append(info.Deps, &debug.Module{Path: "golang.org/x/sys", Version: "v0.41.0", Sum: "h1:Ivj+2Cp/ylzLiEU89QhWblYnOE9zerudt9Ftecq2C6k="})
	}
	for k, v := range map[string]string{"CGO_ENABLED": "0", "-buildmode": "exe", "-compiler": "gc", "-trimpath": "true", "GOOS": goos, "GOARCH": goarch} {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: k, Value: v})
	}
	return info
}
func validBuildInfoFixture() *debug.BuildInfo {
	return validBuildInfoFixtureFor("linux", "amd64")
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
func TestQualifiedPlatformDependencySets(t *testing.T) {
	for _, os := range []string{"darwin", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			t.Run(os+"/"+arch, func(t *testing.T) {
				if err := verifyReleaseBuildInfo(validBuildInfoFixtureFor(os, arch)); err != nil {
					t.Fatalf("exact target dependency set refused: %v", err)
				}
				for name, alter := range map[string]func(*debug.BuildInfo){
					"missing dependency": func(i *debug.BuildInfo) { i.Deps = i.Deps[:len(i.Deps)-1] },
					"wrong sum":          func(i *debug.BuildInfo) { i.Deps[1].Sum = "wrong" },
					"wrong version":      func(i *debug.BuildInfo) { i.Deps[1].Version = "v0.0.0" },
					"replacement":        func(i *debug.BuildInfo) { i.Deps[0].Replace = &debug.Module{Path: "local"} },
					"duplicate":          func(i *debug.BuildInfo) { i.Deps[1] = i.Deps[0] },
					"nil entry":          func(i *debug.BuildInfo) { i.Deps[1] = nil },
					"extra dependency":   func(i *debug.BuildInfo) { i.Deps = append(i.Deps, &debug.Module{Path: "unexpected"}) },
				} {
					t.Run(name, func(t *testing.T) {
						info := validBuildInfoFixtureFor(os, arch)
						alter(info)
						if verifyReleaseBuildInfo(info) == nil {
							t.Fatal("unqualified target dependency accepted")
						}
					})
				}
			})
		}
	}
	for _, os := range []string{"darwin", "linux"} {
		arm64 := validBuildInfoFixtureFor(os, "arm64")
		amd64 := validBuildInfoFixtureFor(os, "amd64")
		arm64.Deps = append(arm64.Deps, amd64.Deps[2])
		if verifyReleaseBuildInfo(arm64) == nil {
			t.Fatal("arm64 accepted amd64-only x/sys")
		}
		arm64 = validBuildInfoFixtureFor(os, "arm64")
		arm64.Deps[1] = amd64.Deps[2]
		if verifyReleaseBuildInfo(arm64) == nil {
			t.Fatal("arm64 accepted x/sys instead of required Intl")
		}
		amd64.Deps = amd64.Deps[:2]
		if verifyReleaseBuildInfo(amd64) == nil {
			t.Fatal("amd64 accepted missing x/sys")
		}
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
