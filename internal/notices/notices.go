// Package notices gathers the licences of everything that is built into rolly into one text.
//
// rolly's own licence (MIT) is the LICENSE file. The libraries, the typefaces and the sorting table
// it carries each have a licence of their own, and several ask that their text comes with every
// copy of the program. Generate collects those texts; the gen command writes them to
// THIRD_PARTY_NOTICES.txt at the top of the repository, which is built into the program
// (`rolly licenses`) and packed into every download. A test fails when that file is out of date.
//
// It reads licence files that are already on this computer (Go's module cache, the Go installation
// and this repository). It never fetches anything.
package notices

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// File is where the gathered text lives, from the top of the repository.
const File = "THIRD_PARTY_NOTICES.txt"

// targets are the systems rolly is released for. A library that only one of them needs still has
// to be listed, so the libraries are gathered for each and joined.
var targets = []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"}

// licencePrefixes are the starts of the file names that hold a licence or a notice. Lists of
// authors and contributors are left out: no licence here asks for them, and they are people's
// names and addresses.
var licencePrefixes = []string{"licence", "license", "copying", "notice", "unlicense"}

type module struct{ path, version, dir string }

type entry struct{ title, file, text string }

// Generate returns the text of THIRD_PARTY_NOTICES.txt for the repository at root. With offline set,
// the go command may only read what is already on this computer, and a missing library is an error.
func Generate(root string, offline bool) ([]byte, error) {
	mods, err := modules(root, offline)
	if err != nil {
		return nil, err
	}
	var entries []entry
	var contents []string
	contents = append(contents, "Go libraries")
	for _, m := range mods {
		title := m.path + " " + m.version
		found, err := licenceFiles(m.dir)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, fmt.Errorf("%s has no licence file in %s; add its licence by hand before releasing", title, m.dir)
		}
		contents = append(contents, "  "+title)
		for _, name := range found {
			e, err := read(title, name, filepath.Join(m.dir, name))
			if err != nil {
				return nil, err
			}
			entries = append(entries, e)
		}
	}

	goroot, err := goEnv(root, "GOROOT")
	if err != nil {
		return nil, err
	}
	const goTitle = "The Go standard library and runtime"
	e, err := read(goTitle, "LICENSE", filepath.Join(goroot, "LICENSE"))
	if err != nil {
		return nil, err
	}
	entries = append(entries, e)
	contents = append(contents, goTitle)

	contents = append(contents, "Typefaces")
	for _, f := range []struct{ name, file string }{
		{"Bricolage Grotesque", "OFL-bricolage-grotesque.txt"},
		{"Inter", "OFL-inter.txt"},
		{"JetBrains Mono", "OFL-jetbrains-mono.txt"},
	} {
		title := "Typeface: " + f.name
		e, err := read(title, f.file, filepath.Join(root, "internal", "web", "static", "fonts", f.file))
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
		contents = append(contents, "  "+f.name)
	}

	// internal/pagerules/collation_table.go was worked out from the sorting rules of ICU, which are
	// Unicode data. The text is ICU's own licence, as shipped inside Node 24.23.0 (its LICENSE file,
	// the section for deps/icu-small), copied on 2026-12-21.
	const sortTitle = "The sorting table (worked out from Unicode's sorting data, through ICU)"
	e, err = read(sortTitle, "unicode-license-v3.txt", filepath.Join(root, "internal", "notices", "extra", "unicode-license-v3.txt"))
	if err != nil {
		return nil, err
	}
	entries = append(entries, e)
	contents = append(contents, sortTitle)

	var b bytes.Buffer
	b.WriteString("Third-party notices for rolly\n")
	b.WriteString("=============================\n\n")
	b.WriteString("rolly itself is under the MIT licence: see the LICENSE file, or run `rolly licenses`.\n")
	b.WriteString("This file holds the licences of everything else that is built into the program:\n")
	b.WriteString("the Go libraries, Go itself, three typefaces and one table of sorting rules.\n")
	b.WriteString("Each text is copied whole from its own project.\n\n")
	b.WriteString("Made by `go run ./internal/notices/gen`. Do not edit it by hand.\n\n")
	b.WriteString("Contents\n--------\n")
	for _, line := range contents {
		b.WriteString("  " + line + "\n")
	}
	rule := strings.Repeat("=", 80)
	for _, e := range entries {
		fmt.Fprintf(&b, "\n%s\n%s\nFile: %s\n%s\n\n%s", rule, e.title, e.file, rule, e.text)
	}
	return b.Bytes(), nil
}

// modules lists the libraries built into cmd/rolly on any of the released systems, sorted by name.
func modules(root string, offline bool) ([]module, error) {
	seen := map[string]module{}
	for _, target := range targets {
		goos, goarch, _ := strings.Cut(target, "/")
		out, err := goTool(root, offline, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"},
			"list", "-deps", "-f", `{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}`, "./cmd/rolly")
		if err != nil {
			if offline {
				return nil, fmt.Errorf("a library that %s needs is not on this computer; run `go mod download` and try again: %w", target, err)
			}
			return nil, err
		}
		for _, line := range strings.Split(out, "\n") {
			parts := strings.Split(strings.TrimSpace(line), "|")
			if len(parts) != 3 || parts[0] == "" {
				continue
			}
			m := module{path: parts[0], version: parts[1], dir: parts[2]}
			if m.dir == "" {
				return nil, fmt.Errorf("%s %s is not on this computer; run `go mod download` first", m.path, m.version)
			}
			seen[m.path] = m
		}
	}
	if len(seen) == 0 {
		return nil, errors.New("the go command listed no libraries for ./cmd/rolly, which cannot be right")
	}
	mods := make([]module, 0, len(seen))
	for _, m := range seen {
		mods = append(mods, m)
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].path < mods[j].path })
	return mods, nil
}

// licenceFiles names the licence and notice files at the top of a library's folder, sorted.
func licenceFiles(dir string) ([]string, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range list {
		if !f.Type().IsRegular() {
			continue
		}
		lower := strings.ToLower(f.Name())
		for _, prefix := range licencePrefixes {
			if strings.HasPrefix(lower, prefix) {
				names = append(names, f.Name())
				break
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

// read loads one licence text. Line endings are made the same on every system, so the gathered text
// is too; nothing else about the text is changed.
func read(title, name, path string) (entry, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the path is a licence file inside a library, the Go installation or this repository
	if err != nil {
		return entry{}, fmt.Errorf("%s: %w", title, err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.TrimRight(text, "\n") + "\n"
	return entry{title: title, file: name, text: text}, nil
}

func goEnv(root, name string) (string, error) {
	out, err := goTool(root, true, nil, "env", name)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(out)
	if value == "" {
		return "", fmt.Errorf("go env %s is empty", name)
	}
	return value, nil
}

// goTool runs the go command in the repository. Offline, it may not reach the network: a library
// that is not on this computer is reported, never fetched.
func goTool(root string, offline bool, env []string, args ...string) (string, error) {
	cmd := exec.Command("go", args...) //nolint:gosec // G204: the arguments are fixed in this file
	cmd.Dir = root
	cmd.Env = append(os.Environ(), env...)
	if offline {
		cmd.Env = append(cmd.Env, "GOPROXY=off", "GOFLAGS=-mod=readonly", "GOTOOLCHAIN=local")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
