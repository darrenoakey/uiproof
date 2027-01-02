package sourceproof

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// pinRecord is the current consumer gate format. The caller's signed gate
// must establish the accepted base and non-shrinking enrollment separately;
// this loader only resolves the immutable, externally pinned candidate.
type pinRecord struct {
	Producer                  string              `json:"uiproof_commit"`
	Kit                       string              `json:"kit"`
	LedgerSHA256              string              `json:"vendored_sha256"`
	NativeQualificationSHA256 string              `json:"native_qualification_sha256,omitempty"`
	Proofs                    map[string]pinProof `json:"proofs"`
}
type pinProof struct {
	Spec            string              `json:"spec"`
	File            string              `json:"file"`
	Scenarios       []string            `json:"scenarios"`
	Faults          []string            `json:"faults"`
	LocalSHA256     string              `json:"local_spec_sha256,omitempty"`
	Clock           *ClockPin           `json:"clock,omitempty"`
	Strict          bool                `json:"strict,omitempty"`
	NativePartition *PartitionReviewPin `json:"native_partition,omitempty"`
}

// ClockPin is a deterministic source-proof boundary admitted only from the
// actual externally verified committed pin. No host clock, timezone or
// locale is inferred from a consumer machine. The first qualified producer
// profiles use UTC or Australia/Sydney and en-US; other profiles need an oracle.
type ClockPin struct {
	EpochMS   *int64 `json:"epoch_ms"`
	TimeZone  string `json:"time_zone"`
	Locale    string `json:"locale"`
	WallClock *bool  `json:"wall_clock,omitempty"`
}

// permitsWallClock is explicit; omitted retains the original full clock
// boundary, false supplies only deterministic Intl/Date name reference.
func (p *ClockPin) permitsWallClock() bool {
	return p != nil && (p.WallClock == nil || *p.WallClock)
}
func (p *ClockPin) validated() (*time.Time, error) {
	if p == nil {
		return nil, nil
	}
	if p.EpochMS == nil || *p.EpochMS < -8640000000000000 || *p.EpochMS > 8640000000000000 || (p.TimeZone != "UTC" && p.TimeZone != "Australia/Sydney") || p.Locale != "en-US" {
		return nil, fmt.Errorf("unqualified deterministic clock boundary")
	}
	clock := time.UnixMilli(*p.EpochMS).UTC()
	return &clock, nil
}

// CommittedProof can only be constructed by loading exact committed bytes;
// there are no exposed mutable source or module maps to self-attest.
type CommittedProof struct {
	repo, commit, pinSHA string
	proofName            string
	pin                  pinRecord
	entry                pinProof
	spec, binder         string
	source               Source
	files                map[string]PinnedModule
}

var localSpecName = regexp.MustCompile(`^[a-z0-9-]+\.mjs$`)

// OpenCommittedProof requires the signed gate's externally determined
// candidate commit and pin digest. It reads the ledger, source, kit and local
// spec exclusively from that commit, never a working-tree substitute.
func OpenCommittedProof(ctx context.Context, repo, commit, pinFile, expectedPinSHA, name string) (*CommittedProof, error) {
	pinSource, err := regularSource(ctx, repo, commit, pinFile)
	if err != nil {
		return nil, err
	}
	if !sha256ID.MatchString(expectedPinSHA) || SHA256([]byte(pinSource.Text)) != expectedPinSHA {
		return nil, fmt.Errorf("candidate proof pin differs from signed digest")
	}
	var pin pinRecord
	if err = json.Unmarshal([]byte(pinSource.Text), &pin); err != nil {
		return nil, err
	}
	entry, ok := pin.Proofs[name]
	if !ok || len(entry.Scenarios) == 0 || !exactNames(entry.Scenarios, entry.Scenarios) || !exactNames(entry.Faults, entry.Faults) {
		return nil, fmt.Errorf("invalid proof enrollment %q", name)
	}
	if _, err = entry.Clock.validated(); err != nil {
		return nil, err
	}
	if err = validateFile(pin.Kit); err != nil {
		return nil, err
	}
	files, err := committedVendor(ctx, repo, commit, pin)
	if err != nil {
		return nil, err
	}
	if err := validateFile(entry.Spec); err != nil {
		return nil, err
	}
	spec := path.Join(pin.Kit, entry.Spec)
	if entry.LocalSHA256 != "" {
		if !localSpecName.MatchString(entry.Spec) || !sha256ID.MatchString(entry.LocalSHA256) {
			return nil, fmt.Errorf("invalid local proof pin")
		}
		spec = path.Join(pin.Kit+"-local", entry.Spec)
		local, err := regularSource(ctx, repo, commit, spec)
		if err != nil {
			return nil, err
		}
		if SHA256([]byte(local.Text)) != entry.LocalSHA256 {
			return nil, fmt.Errorf("local spec digest mismatch")
		}
		files[spec] = PinnedModule{Text: local.Text, SHA256: entry.LocalSHA256}
	}
	if _, ok = files[spec]; !ok {
		return nil, fmt.Errorf("enrolled spec absent from verified committed kit")
	}
	binder := path.Join(pin.Kit, "bind.mjs")
	if _, ok = files[binder]; !ok {
		return nil, fmt.Errorf("producer binder absent from verified kit")
	}
	source, err := regularSource(ctx, repo, commit, entry.File)
	if err != nil {
		return nil, err
	}
	return &CommittedProof{repo: repo, commit: commit, pinSHA: expectedPinSHA, proofName: name, pin: pin, entry: entry, spec: spec, binder: binder, source: source, files: files}, nil
}

type treeMember struct{ blob, mode string }

func treeMembers(ctx context.Context, repo, commit, root string) (map[string]treeMember, error) {
	if err := verifyCommit(ctx, repo, commit); err != nil {
		return nil, err
	}
	if err := validateFile(root); err != nil {
		return nil, err
	}
	raw, err := git(ctx, repo, "ls-tree", "-r", "-z", commit, "--", root)
	if err != nil {
		return nil, err
	}
	out := map[string]treeMember{}
	for _, record := range strings.Split(string(raw), "\x00") {
		if record == "" {
			continue
		}
		meta, file, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[1] != "blob" || !objectID.MatchString(fields[2]) || (fields[0] != "100644" && fields[0] != "100755") {
			return nil, fmt.Errorf("nonregular or invalid committed member %q", file)
		}
		if err := validateFile(file); err != nil {
			return nil, err
		}
		if file != root && !strings.HasPrefix(file, root+"/") {
			return nil, fmt.Errorf("tree member escaped requested root")
		}
		if _, exists := out[file]; exists {
			return nil, fmt.Errorf("duplicate committed member %q", file)
		}
		out[file] = treeMember{blob: fields[2], mode: fields[0]}
	}
	return out, nil
}

func regularSource(ctx context.Context, repo, commit, file string) (Source, error) {
	members, err := treeMembers(ctx, repo, commit, file)
	if err != nil {
		return Source{}, err
	}
	member, ok := members[file]
	if len(members) != 1 || !ok {
		return Source{}, fmt.Errorf("source %q is not a committed regular file", file)
	}
	source, err := ReadGit(ctx, repo, commit, file)
	if err != nil {
		return Source{}, err
	}
	if source.Blob != member.blob {
		return Source{}, fmt.Errorf("committed object changed while reading %q", file)
	}
	return source, nil
}

func committedVendor(ctx context.Context, repo, commit string, pin pinRecord) (map[string]PinnedModule, error) {
	if !objectID.MatchString(pin.Producer) || !sha256ID.MatchString(pin.LedgerSHA256) {
		return nil, fmt.Errorf("invalid producer identity pin")
	}
	ledgerFile := path.Join(pin.Kit, "VENDORED.json")
	ledgerSource, err := regularSource(ctx, repo, commit, ledgerFile)
	if err != nil {
		return nil, err
	}
	if SHA256([]byte(ledgerSource.Text)) != pin.LedgerSHA256 {
		return nil, fmt.Errorf("committed vendored ledger digest mismatch")
	}
	var ledger Vendor
	if err = json.Unmarshal([]byte(ledgerSource.Text), &ledger); err != nil {
		return nil, err
	}
	if ledger.Commit != pin.Producer || len(ledger.Files) == 0 {
		return nil, fmt.Errorf("committed vendored producer mismatch")
	}
	members, err := treeMembers(ctx, repo, commit, pin.Kit)
	if err != nil {
		return nil, err
	}
	if len(members) != len(ledger.Files)+1 {
		return nil, fmt.Errorf("committed kit file set differs from ledger")
	}
	if _, ok := members[ledgerFile]; !ok {
		return nil, fmt.Errorf("ledger absent from committed kit")
	}
	// The exact committed kit tree already binds each path to a regular
	// blob. Resolve all unambiguously framed commit:path requests again in
	// one Git batch, then retain the original independent digest checks.
	// Lawful paths outside the line protocol use ReadGit unchanged.
	var batch, fallback []gitBatchSourceRequest
	expected := map[string]string{}
	for relative, digest := range ledger.Files {
		if err = validateFile(relative); err != nil {
			return nil, err
		}
		if relative == "VENDORED.json" || !sha256ID.MatchString(digest) {
			return nil, fmt.Errorf("invalid ledger member")
		}
		full := path.Join(pin.Kit, relative)
		member, ok := members[full]
		if !ok {
			return nil, fmt.Errorf("ledger member missing: %q", relative)
		}
		expected[full] = digest
		request := gitBatchSourceRequest{file: full, blob: member.blob}
		if gitBatchPathSupported(full) {
			batch = append(batch, request)
		} else {
			fallback = append(fallback, request)
		}
	}
	sort.Slice(batch, func(i, j int) bool { return batch[i].file < batch[j].file })
	sources, err := readGitBatch(ctx, repo, commit, batch)
	if err != nil {
		return nil, err
	}
	for _, request := range fallback {
		source, err := ReadGit(ctx, repo, commit, request.file)
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	files := map[string]PinnedModule{}
	for _, source := range sources {
		digest, ok := expected[source.File]
		member := members[source.File]
		if !ok || source.Blob != member.blob || SHA256([]byte(source.Text)) != digest {
			return nil, fmt.Errorf("committed ledger member drift: %q", source.File)
		}
		if _, duplicate := files[source.File]; duplicate {
			return nil, fmt.Errorf("duplicate committed ledger source %q", source.File)
		}
		files[source.File] = PinnedModule{Text: source.Text, SHA256: digest}
	}
	if len(files) != len(ledger.Files) {
		return nil, fmt.Errorf("committed kit batch did not verify every ledger member")
	}
	return files, nil
}

// RunCommittedCase does not accept arbitrary source, modules, or mutation
// edits from a caller. Named cases and mutations must exist in the signed pin
// and actual reviewed spec. Module inputs are discovered from that spec and
// read from the same committed source tree by Go. This remains evidence only
// until the producer's full native differential and signed release pass.
func RunCommittedCase(ctx context.Context, p *CommittedProof, name, mutant string, strict bool, limits SearchLimits, stderr interface{ Write([]byte) (int, error) }) (NativeEvidence, error) {
	if p == nil || !contains(p.entry.Scenarios, name) || (mutant != "" && !contains(p.entry.Faults, mutant)) {
		return NativeEvidence{}, fmt.Errorf("case/mutant not in committed enrollment")
	}
	return NativeCase(ctx, NativeCaseInput{pinned: p, mutantName: mutant, Case: name, Strict: strict, Limits: limits}, stderr)
}
func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
