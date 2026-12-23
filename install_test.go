package rolly_test

// The install scripts are run the way a person runs them, against a pretend release served on this
// computer. The home folder is a temporary one, and nothing touches the network.

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const pretend = "9.9.9"

func buildRolly(t *testing.T) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "rolly.exe")
	cmd := exec.Command("go", "build", "-ldflags", "-X main.version="+pretend, "-o", out, "./cmd/rolly")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build rolly: %v\n%s", err, msg)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func tarball(t *testing.T, program []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	err := tw.WriteHeader(&tar.Header{Name: "rolly", Mode: 0o755, Size: int64(len(program))})
	if err == nil {
		_, err = tw.Write(program)
	}
	if err != nil || tw.Close() != nil || gz.Close() != nil {
		t.Fatal("make the tarball", err)
	}
	return b.Bytes()
}

func zipped(t *testing.T, program []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create("rolly.exe")
	if err == nil {
		_, err = w.Write(program)
	}
	if err != nil || zw.Close() != nil {
		t.Fatal("make the zip", err)
	}
	return b.Bytes()
}

// release serves files the way GitHub serves a release. With damaged set, a download is not what the
// list of checksums says it is.
func release(t *testing.T, files map[string][]byte, damaged bool) string {
	t.Helper()
	var sums strings.Builder
	for name, body := range files {
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(body), name)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/download/checksums.txt", "/download/v" + pretend + "/checksums.txt":
			_, _ = w.Write([]byte(sums.String()))
			return
		}
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/download/v"+pretend+"/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if damaged {
			body = append([]byte("x"), body...)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func installEnv(home, url string) []string {
	return append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "ROLLY_DOWNLOAD_URL="+url, "ROLLY_VERSION=")
}

// check runs one script against a good release and a damaged one.
func check(t *testing.T, program, installed string, files map[string][]byte, command ...string) {
	t.Helper()
	run := func(home, url string) (string, error) {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Env = installEnv(home, url)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	home := t.TempDir()
	out, err := run(home, release(t, files, true))
	if err == nil || !strings.Contains(out, "checksum") {
		t.Errorf("%s with a damaged download: %v\n%s", program, err, out)
	}
	if _, err := os.Stat(filepath.Join(home, ".rolly")); !os.IsNotExist(err) {
		t.Errorf("%s installed something from a damaged download", program)
	}

	url := release(t, files, false)
	// Twice: the second run is an upgrade over the first.
	for range 2 {
		if out, err = run(home, url); err != nil || !strings.Contains(out, "Installed") {
			t.Fatalf("%s: %v\n%s", program, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".rolly", "bin", installed)); err != nil {
		t.Fatalf("%s did not put the program in place: %v\n%s", program, err, out)
	}
	if installed == "rolly" || runtime.GOOS == "windows" {
		got, err := exec.Command(filepath.Join(home, ".rolly", "bin", installed), "version").Output()
		if err != nil || !strings.Contains(string(got), pretend) {
			t.Errorf("the installed program: %q %v", got, err)
		}
	}
}

func TestInstallScripts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds rolly")
	}
	program := buildRolly(t)

	t.Run("sh", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("install.sh is for a Mac or Linux")
		}
		name := fmt.Sprintf("rolly_%s_%s_%s.tar.gz", pretend, runtime.GOOS, runtime.GOARCH)
		check(t, "install.sh", "rolly", map[string][]byte{name: tarball(t, program)}, "sh", "install.sh")
	})

	// On Windows this is the real test. Elsewhere, where PowerShell is installed, it checks the
	// downloading and unpacking, with this system's program standing in for the Windows one.
	for _, shell := range []string{"powershell", "pwsh"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(shell + " is not installed")
			}
			name := fmt.Sprintf("rolly_%s_windows_%s.zip", pretend, runtime.GOARCH)
			check(t, "install.ps1", "rolly.exe", map[string][]byte{name: zipped(t, program)},
				path, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", "install.ps1")
		})
	}
}
