// Command gen writes THIRD_PARTY_NOTICES.txt, the licences of everything built into rolly.
//
// Run it from the top of the repository after adding, removing or updating a library, a typeface or
// the sorting table:
//
//	go run ./internal/notices/gen
//
// With -check it writes nothing and fails if the file is out of date.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/agentic-incubator/rolly/internal/notices"
)

func main() {
	check := flag.Bool("check", false, "write nothing; fail if the file is out of date")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return fmt.Errorf("run this from the top of the repository (no go.mod in %s)", root)
	}
	want, err := notices.Generate(root, false)
	if err != nil {
		return err
	}
	path := filepath.Join(root, notices.File)
	if check {
		have, err := os.ReadFile(path) //nolint:gosec // G304: a fixed file name in this repository
		if err != nil {
			return err
		}
		if !bytes.Equal(have, want) {
			return fmt.Errorf("%s is out of date; run `go run ./internal/notices/gen`", notices.File)
		}
		fmt.Printf("%s is up to date.\n", notices.File)
		return nil
	}
	if err := os.WriteFile(path, want, 0o644); err != nil { //nolint:gosec // G306: a public file in the repository
		return err
	}
	fmt.Printf("Wrote %s (%d bytes).\n", notices.File, len(want))
	return nil
}
