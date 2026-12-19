// Package localfile resolves and reads local files used as resources.
//
// A local resource may only resolve to a file at or below the process's current
// working directory. Resolution follows symlinks before checking containment,
// and reads go through an os.Root bound to that directory so a symlink swap
// between resolution and the read cannot escape the directory tree.
package localfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrOutsideWorkingDirectory reports that a local resource resolves outside
// the current working directory tree.
var ErrOutsideWorkingDirectory = errors.New("local file is outside the current working directory")

// IsHTTPURL reports whether target uses an http(s) URL scheme. All other
// values are local file resources.
func IsHTTPURL(target string) bool {
	target = strings.TrimSpace(target)
	return hasFoldPrefix(target, "http://") || hasFoldPrefix(target, "https://")
}

// Read resolves target as a local file and returns its contents. Relative paths
// are based at the current working directory. The returned bytes are read from
// the resolved, canonical path rather than directly from target.
func Read(target string) ([]byte, error) {
	rootPath, canonicalPath, relativePath, err := resolve(target)
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, fmt.Errorf("open working directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	// relativePath came from the canonical path. root additionally guarantees
	// that no component can escape rootPath if the filesystem changes between
	// resolution and this read.
	data, err := root.ReadFile(relativePath)
	if err != nil {
		return nil, fmt.Errorf("read canonical path %s: %w", canonicalPath, err)
	}
	return data, nil
}

// Resolve returns the canonical absolute path for a local resource after
// confirming that it is within the current working directory tree.
func Resolve(target string) (string, error) {
	_, canonicalPath, _, err := resolve(target)
	return canonicalPath, err
}

func resolve(target string) (rootPath, canonicalPath, relativePath string, err error) {
	pathText, err := localPath(target)
	if err != nil {
		return "", "", "", err
	}

	workingDir, err := os.Getwd()
	if err != nil {
		return "", "", "", fmt.Errorf("get working directory: %w", err)
	}
	workingDir, err = filepath.Abs(workingDir)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve working directory: %w", err)
	}
	rootPath, err = filepath.EvalSymlinks(workingDir)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve working directory: %w", err)
	}
	rootPath, err = filepath.Abs(rootPath)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve working directory: %w", err)
	}

	if filepath.VolumeName(pathText) != "" && !filepath.IsAbs(pathText) {
		return "", "", "", fmt.Errorf("%w: %q uses a drive-relative path", ErrOutsideWorkingDirectory, target)
	}
	candidate := pathText
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(rootPath, candidate)
	}
	candidate = filepath.Clean(candidate)
	// Reject an obviously external path before filepath.EvalSymlinks touches
	// it. Absolute paths spelled through the working directory's pre-symlink
	// alias are allowed; the canonical containment check below still runs.
	if !pathWithin(rootPath, candidate) && !pathWithin(workingDir, candidate) {
		return "", "", "", fmt.Errorf("%w: %q", ErrOutsideWorkingDirectory, target)
	}

	canonicalPath, err = filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve local file %q: %w", target, err)
	}
	canonicalPath, err = filepath.Abs(canonicalPath)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve local file %q: %w", target, err)
	}

	relativePath, err = filepath.Rel(rootPath, canonicalPath)
	if err != nil {
		return "", "", "", fmt.Errorf("check local file %q: %w", target, err)
	}
	if filepath.IsAbs(relativePath) || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		return "", "", "", fmt.Errorf("%w: %q", ErrOutsideWorkingDirectory, target)
	}
	if relativePath == "." {
		return "", "", "", fmt.Errorf("local file %q names the working directory", target)
	}

	return rootPath, canonicalPath, relativePath, nil
}

// localPath converts a local resource target to filesystem path text. The
// file:// spelling supported by the CLI is accepted, but it receives the same
// working-directory checks as every other local path.
func localPath(target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", errors.New("local file path is empty")
	}
	if hasFoldPrefix(target, "file://") {
		target = target[len("file://"):]
		if target == "" {
			return "", errors.New("local file path is empty")
		}
		// Accept file:///C:/path as well as the legacy file://C:/path form on
		// Windows. Both still have to resolve inside the working directory.
		if runtime.GOOS == "windows" && len(target) >= 3 && target[0] == '/' && isASCIIAlpha(target[1]) && target[2] == ':' {
			target = target[1:]
		}
	}
	return target, nil
}

func pathWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasFoldPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func isASCIIAlpha(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
