// Package sourceproof implements the native source-verification host. It does
// not decide whether a proof holds; that requires execution of its actual JS.
package sourceproof

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var objectID = regexp.MustCompile("^[0-9a-f]{40}$")

// Source is the immutable input to the source executor. Text has not been
// rewritten, and Blob is the Git object id of those exact UTF-8 bytes.
type Source struct {
	Commit string
	File   string
	Blob   string
	Text   string
}

func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func blobID(data []byte) string {
	h := sha1.New() // Git SHA-1 object identity, not a security checksum
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func validateFile(file string) error {
	// Only explicitly named repository-relative inputs; never a revision
	// expression, absolute path or a path escaping the supplied tree.
	if file == "." || !fs.ValidPath(file) || strings.ContainsAny(file, "\x00\\") || path.Clean(file) != file {
		return fmt.Errorf("invalid source input path %q", file)
	}
	return nil
}

func checkedSource(commit, file, blob string, raw []byte) (Source, error) {
	if !utf8.Valid(raw) {
		return Source{}, fmt.Errorf("source %q is not valid UTF-8; no verdict", file)
	}
	if blobID(raw) != blob {
		return Source{}, fmt.Errorf("source %q does not match blob %s", file, blob)
	}
	return Source{Commit: commit, File: file, Blob: blob, Text: string(raw)}, nil
}

func gitCommand(ctx context.Context, repo string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "--literal-pathspecs", "-C", repo}, args...)...)
	// Never inherit mutable Git routing/config/object environment from the
	// consuming process. Local committed objects are sufficient; no fetch.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"),
		"LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1",
		"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
	return cmd
}

func git(ctx context.Context, repo string, args ...string) ([]byte, error) {
	cmd := gitCommand(ctx, repo, args...)
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return data, nil
}

func verifyCommit(ctx context.Context, repo, commit string) error {
	if !objectID.MatchString(commit) {
		return fmt.Errorf("name the commit by its full id")
	}
	id, err := git(ctx, repo, "rev-parse", "--verify", commit+"^{commit}")
	if err != nil || strings.TrimSpace(string(id)) != commit {
		return fmt.Errorf("not an exact committed identity %q: %v", commit, err)
	}
	return nil
}

// ObjectID is the exact object at a full commit id and a relative path,
// including a directory when a proof prepares an input tree identity.
func ObjectID(ctx context.Context, repo, commit, file string) (string, error) {
	if err := verifyCommit(ctx, repo, commit); err != nil {
		return "", err
	}
	if err := validateFile(file); err != nil {
		return "", err
	}
	id, err := git(ctx, repo, "rev-parse", commit+":"+file)
	if err != nil {
		return "", err
	}
	blob := strings.TrimSpace(string(id))
	if !objectID.MatchString(blob) {
		return "", fmt.Errorf("invalid git object id for %q", file)
	}
	return blob, nil
}

// ReadGit reads by the resolved blob identity, not by the mutable worktree.
// Git refuses trees or other objects when cat-file is asked for a blob.
func ReadGit(ctx context.Context, repo, commit, file string) (Source, error) {
	blob, err := ObjectID(ctx, repo, commit, file)
	if err != nil {
		return Source{}, err
	}
	raw, err := git(ctx, repo, "cat-file", "blob", blob)
	if err != nil {
		return Source{}, err
	}
	return checkedSource(commit, file, blob, raw)
}

// A batch request retains the exact regular-file identity independently
// established by treeMembers. Its commit:path expression is resolved again
// by git cat-file, and the returned bytes are independently checked.
type gitBatchSourceRequest struct {
	file string
	blob string
}

// Restrict the line protocol to unambiguous ASCII paths. Any other lawful
// path keeps the original ReadGit route, including every original check.
// In particular, never interpolate a newline or argument-like data into
// cat-file's input framing.
func gitBatchPathSupported(file string) bool {
	if validateFile(file) != nil {
		return false
	}
	for i := 0; i < len(file); i++ {
		c := file[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '/' || c == '.' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// readGitBatch uses the same sterile Git environment and exact committed
// identity checks as ReadGit. A batch failure is a refusal, not a reason
// to retry via another reader. No source or receipt is cached across proofs.
func readGitBatch(ctx context.Context, repo, commit string, requests []gitBatchSourceRequest) ([]Source, error) {
	if len(requests) == 0 {
		return nil, nil
	}
	if err := verifyCommit(ctx, repo, commit); err != nil {
		return nil, err
	}
	var input strings.Builder
	for _, request := range requests {
		if !gitBatchPathSupported(request.file) || !objectID.MatchString(request.blob) {
			return nil, fmt.Errorf("invalid committed batch source request")
		}
		input.WriteString(commit)
		input.WriteByte(':')
		input.WriteString(request.file)
		input.WriteByte('\n')
	}
	cmd := gitCommand(ctx, repo, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(input.String())
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git cat-file --batch: %w", err)
	}
	return parseGitBatchSources(commit, requests, raw)
}

// cat-file --batch returns "<oid> blob <size>\n<raw bytes>\n" for each
// request, in input order. Require the exact expected object identity, a
// canonical decimal size, complete byte framing, independent SHA-1 and
// UTF-8 validation, and EOF after the last response. Do not accept Git's
// missing/ambiguous object records, partial output, or extra objects.
func parseGitBatchSources(commit string, requests []gitBatchSourceRequest, raw []byte) ([]Source, error) {
	sources := make([]Source, 0, len(requests))
	for _, request := range requests {
		lineEnd := bytes.IndexByte(raw, '\n')
		if lineEnd < 0 {
			return nil, fmt.Errorf("missing committed batch object header for %q", request.file)
		}
		fields := strings.Split(string(raw[:lineEnd]), " ")
		if len(fields) != 3 || fields[0] != request.blob || fields[1] != "blob" {
			return nil, fmt.Errorf("invalid committed batch object identity for %q", request.file)
		}
		size, err := strconv.ParseUint(fields[2], 10, 64)
		if err != nil || strconv.FormatUint(size, 10) != fields[2] {
			return nil, fmt.Errorf("invalid committed batch object size for %q", request.file)
		}
		raw = raw[lineEnd+1:]
		if size >= uint64(len(raw)) {
			return nil, fmt.Errorf("truncated committed batch object for %q", request.file)
		}
		n := int(size)
		if raw[n] != '\n' {
			return nil, fmt.Errorf("invalid committed batch object delimiter for %q", request.file)
		}
		source, err := checkedSource(commit, request.file, request.blob, raw[:n])
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
		raw = raw[n+1:]
	}
	if len(raw) != 0 {
		return nil, fmt.Errorf("unexpected extra committed batch output")
	}
	return sources, nil
}

// ReadTree is the explicit working-tree mode, never a fallback for ReadGit.
// OpenRoot keeps symlink resolution from escaping the requested tree.
func ReadTree(dir, file string) (Source, error) {
	if err := validateFile(file); err != nil {
		return Source{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Source{}, err
	}
	defer root.Close()
	raw, err := root.ReadFile(filepath.FromSlash(file))
	if err != nil {
		return Source{}, err
	}
	return checkedSource("working tree", file, blobID(raw), raw)
}
