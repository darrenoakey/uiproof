// Package sourceproof implements the native source-verification host. It does
// not decide whether a proof holds; that requires execution of its actual JS.
package sourceproof

import (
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

func git(ctx context.Context, repo string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "--literal-pathspecs", "-C", repo}, args...)...)
	// Never inherit mutable Git routing/config/object environment from the
	// consuming process. Local committed objects are sufficient; no fetch.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"),
		"LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1",
		"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}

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
