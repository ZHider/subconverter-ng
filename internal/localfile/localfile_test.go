package localfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadResolvesPathsInsideWorkingDirectory(t *testing.T) {
	work := t.TempDir()
	dataDir := filepath.Join(work, "data", "nested")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dataDir, "config.ini")
	if err := os.WriteFile(file, []byte("local-config"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)

	for _, target := range []string{
		"data/nested/config.ini",
		"./data/nested/../nested/config.ini",
		file,
		"file://" + file,
	} {
		t.Run(target, func(t *testing.T) {
			got, err := Read(target)
			if err != nil {
				t.Fatalf("Read(%q): %v", target, err)
			}
			if string(got) != "local-config" {
				t.Errorf("Read(%q) = %q, want local-config", target, got)
			}
		})
	}

	canonical, err := Resolve("data/nested/../nested/config.ini")
	if err != nil {
		t.Fatal(err)
	}
	wantCanonical, err := filepath.EvalSymlinks(file)
	if err != nil {
		t.Fatal(err)
	}
	if canonical != wantCanonical {
		t.Errorf("Resolve() = %q, want %q", canonical, wantCanonical)
	}
}

func TestReadRejectsPathsOutsideWorkingDirectory(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)

	for _, target := range []string{
		"../secret.txt",
		outside,
		"file://" + outside,
	} {
		t.Run(target, func(t *testing.T) {
			_, err := Read(target)
			if !errors.Is(err, ErrOutsideWorkingDirectory) {
				t.Fatalf("Read(%q) error = %v, want ErrOutsideWorkingDirectory", target, err)
			}
		})
	}
}

func TestReadRejectsSymlinksThatEscapeWorkingDirectory(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideDir := filepath.Join(base, "outside")
	if err := os.Mkdir(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(work, "file-link")); err != nil {
		t.Skipf("creating symlinks is unavailable: %v", err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(work, "dir-link")); err != nil {
		t.Skipf("creating directory symlinks is unavailable: %v", err)
	}
	t.Chdir(work)

	for _, target := range []string{"file-link", "dir-link/secret.txt"} {
		t.Run(target, func(t *testing.T) {
			_, err := Read(target)
			if !errors.Is(err, ErrOutsideWorkingDirectory) {
				t.Fatalf("Read(%q) error = %v, want ErrOutsideWorkingDirectory", target, err)
			}
		})
	}
}

func TestReadFollowsSymlinkInsideWorkingDirectory(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(work, "config.ini")
	if err := os.WriteFile(targetFile, []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetFile, filepath.Join(work, "config-link.ini")); err != nil {
		t.Skipf("creating symlinks is unavailable: %v", err)
	}
	t.Chdir(work)

	got, err := Read("config-link.ini")
	if err != nil {
		t.Fatalf("Read(): %v", err)
	}
	if string(got) != "inside" {
		t.Errorf("Read() = %q, want inside", got)
	}
}
