package notices

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	rolly "github.com/agentic-incubator/rolly"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above this package")
		}
		dir = parent
	}
}

// The file built into rolly must be the one Generate makes today. It goes out of date when a library
// is added, removed or updated, and then a copy of rolly would carry the wrong licences.
func TestTheNoticesFileIsUpToDate(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the go command is not on the PATH")
	}
	want, err := Generate(repoRoot(t), true)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != rolly.ThirdPartyNotices {
		t.Fatalf("%s is out of date (%d bytes built in, %d bytes expected). Run: go run ./internal/notices/gen", File, len(rolly.ThirdPartyNotices), len(want))
	}
}

func TestWhatTheNoticesHold(t *testing.T) {
	text := rolly.ThirdPartyNotices
	for _, want := range []string{
		"modernc.org/sqlite v", "github.com/BurntSushi/toml v", "The Go standard library and runtime",
		"Typeface: Inter", "SIL OPEN FONT LICENSE", "UNICODE LICENSE V3", "Redistribution and use in source and binary forms",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the notices do not mention %q", want)
		}
	}
	if strings.Contains(text, "\r") {
		t.Error("the notices hold Windows line endings; every system must build in the same text")
	}
	if !strings.HasPrefix(rolly.License, "MIT License") {
		t.Errorf("rolly's own licence should be MIT, got %q", strings.SplitN(rolly.License, "\n", 2)[0])
	}
}

func TestLicenceFilesLeavesOutPeopleLists(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"LICENSE", "LICENSE-3RD-PARTY.md", "COPYING", "NOTICE.txt", "AUTHORS", "CONTRIBUTORS", "PATENTS", "README.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "licenses"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := licenceFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := "COPYING LICENSE LICENSE-3RD-PARTY.md NOTICE.txt"
	if strings.Join(got, " ") != want {
		t.Errorf("licence files = %q, want %q", strings.Join(got, " "), want)
	}
}
