// Command rolly is a private rolodex that runs on your own computer.
//
// This build step has the foundation only: making the data folder, checking it, bringing data in,
// backing it up and looking people up. The screens and the agent door come in later steps
// (docs/plans/build-plan.md).
//
// The layout of this package: main.go starts a command, and every command lives in a file of its
// own. To add a command, write its file and add one line to commands.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	rolly "github.com/agentic-incubator/rolly"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/datadir"
	"github.com/agentic-incubator/rolly/internal/store"
)

// stdin is where `rolly mcp` reads an agent's requests from. Tests swap it.
var stdin io.Reader = os.Stdin

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

// Exit codes.
const (
	exitOK      = 0
	exitFailure = 1 // the command could not do what was asked
	exitUsage   = 2 // the command line was not understood
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	env, err := datadir.OSEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "rolly:", err)
		stop()
		os.Exit(exitFailure)
	}
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, env)
	stop()
	os.Exit(code)
}

// app is what a command needs from the outside world.
type app struct {
	stdout, stderr io.Writer
	env            datadir.Env
	dataDir        string // the --data-dir flag
	collection     string // the --collection flag
	now            func() time.Time
}

func (a *app) out(format string, args ...any) { fmt.Fprintf(a.stdout, format, args...) }

// sayUpgrade tells the owner when opening the database upgraded it, and where the copy from before is.
func (a *app) sayUpgrade(db *store.DB) {
	if from, copyPath := db.Upgraded(); from != 0 {
		fmt.Fprintf(a.stderr, "rolly upgraded your database to work with this version (from format %d to %d). A copy from just before is at %s\n", from, store.SchemaVersion(), copyPath)
	}
}

// usageError is a command line that was not understood.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error { return usageError{fmt.Sprintf(format, args...)} }

type command struct {
	name    string
	summary string
	usage   string // the lines after "rolly "
	run     func(ctx context.Context, a *app, args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"init", "Make your data folder and an empty rolodex", "init [--collection <name> | --data-dir <folder>]", cmdInit},
		{"collections", "List your collections of contacts", "collections", cmdCollections},
		{"doctor", "Check that the data folder and database are in good order", "doctor", cmdDoctor},
		{"import", "Bring data in: the rolodex page's data, a LinkedIn file, or photos",
			"import page <folder> [--marks first|skip|replace]\n  rolly import linkedin <Connections.csv>\n  rolly import photos <photos-thumbs.json>", cmdImport},
		{"backup", "Save everything into one file", "backup [--to <folder>]", cmdBackup},
		{"restore", "Put a backup back, into a place with no contacts in it", "restore <backup.zip> [--collection <name> | --data-dir <folder>]", cmdRestore},
		{"serve", "Open your rolodex in a browser, on this computer only", "serve [--port <number>] [--remote-port <number>]", cmdServe},
		{"mcp", "Let an AI agent on this computer use your rolodex (the agent starts this itself)", "mcp", cmdMCP},
		{"find", "Look people up, or list them the way the screen does",
			"find [--staff] [--hidden] [--limit <n>] [--offset <n>] [--json] <words>\n  rolly find [--view <view>] [--details email|no_email|multi_core] [--source <source>]... [--sort <order>] [--reverse] [words]", cmdFind},
		{"show", "Show everything about one person", "show [--json] <id>", cmdShow},
		{"insights", "Read a pattern report: who is going cold, where you talk, who helped whom",
			"insights [--json]\n  rolly insights <report> [--limit <n>] [--offset <n>] [--json]", cmdInsights},
		{"enrich", "Fill gaps with Hunter.io: roles, emails and more (needs your Hunter key)",
			"enrich <id> [--want role,emails,company,location,phones] [--company <name>] [--domain <domain>] [--dry-run]\n  rolly enrich --view <view> | --details <which> | --everyone [--want ...] [--dry-run] [--yes]\n  rolly enrich --resume | --undo", cmdEnrich},
		{"embed", "Make the index that finds people by meaning (needs a model on this computer)", "embed [--status] [--json]", cmdEmbed},
		{"similar", "Find people by meaning: like one person, or like some words",
			"similar [--limit <n>] [--json] <id>\n  rolly similar [--limit <n>] [--json] --to \"<words>\"", cmdSimilar},
		{"meta", "Show the lists, fields and views, and set a source's label or a setting",
			"meta show [--json]\n  rolly meta source <name or key> [--short <label>] [--core yes|no] [--position <place>]\n  rolly meta set <setting> <value>", cmdMeta},
		{"demo", "Make a practice rolodex of made-up people to try rolly with", "demo <new folder>", cmdDemo},
		{"licenses", "Show rolly's licence and the licences of what it carries", "licenses", cmdLicenses},
		{"version", "Say which rolly this is", "version", cmdVersion},
	}
}

func usageText() string {
	var b strings.Builder
	b.WriteString("rolly: a private rolodex that runs on your own computer.\n\nUsage:\n  rolly <command> [--collection <name> | --data-dir <folder>]\n\nCommands:\n")
	for _, c := range commands {
		fmt.Fprintf(&b, "  %-11s %s\n", c.name, c.summary)
	}
	b.WriteString("\nYour data stays in one folder on this computer. `rolly init` makes it; `rolly doctor` shows where it is.\n" +
		"Keep separate lists with --collection, such as --collection ces-2027.\n" +
		"Run `rolly help <command>` for how to use a command.\n")
	return b.String()
}

// run is the whole program: it reads the command line, runs one command and returns the exit code.
// Tests call it directly.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, env datadir.Env) int {
	a := &app{stdout: stdout, stderr: stderr, env: env, now: time.Now}
	global := flag.NewFlagSet("rolly", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	global.StringVar(&a.dataDir, "data-dir", "", "")
	global.StringVar(&a.collection, "collection", "", "")
	var showVersion bool
	global.BoolVar(&showVersion, "version", false, "")
	if err := global.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			a.out("%s", usageText())
			return exitOK
		}
		fmt.Fprintf(stderr, "rolly: %v\n\n%s", err, usageText())
		return exitUsage
	}
	rest := global.Args()
	if showVersion {
		rest = []string{"version"}
	}
	if len(rest) == 0 {
		fmt.Fprint(stderr, usageText())
		return exitUsage
	}
	name, rest := rest[0], rest[1:]
	help := false
	if name == "help" {
		if len(rest) == 0 {
			a.out("%s", usageText())
			return exitOK
		}
		name, rest, help = rest[0], nil, true
	}
	for _, c := range commands {
		if c.name != name {
			continue
		}
		if help {
			a.out("%s.\n\nUsage:\n  rolly %s\n", c.summary, c.usage)
			return exitOK
		}
		err := c.run(ctx, a, rest)
		var usage usageError
		switch {
		case err == nil:
			return exitOK
		case errors.Is(err, flag.ErrHelp):
			a.out("%s.\n\nUsage:\n  rolly %s\n", c.summary, c.usage)
			return exitOK
		case errors.As(err, &usage):
			fmt.Fprintf(stderr, "rolly %s: %s\n\nUsage:\n  rolly %s\n", c.name, usage.msg, c.usage)
			return exitUsage
		case errors.Is(err, errReported):
			return exitFailure
		}
		fmt.Fprintf(stderr, "rolly %s: %v\n", c.name, err)
		return exitFailure
	}
	fmt.Fprintf(stderr, "rolly: there is no command %q.\n\n%s", name, usageText())
	return exitUsage
}

func errNoCollection(name string) error {
	return fmt.Errorf("there is no collection called %s. Make it with: rolly init --collection %s. `rolly collections` lists the ones you have", name, name)
}

// errReported means the command already said what went wrong.
var errReported = errors.New("already reported")

// flags makes a command's flag set. A flag it does not know is a usage error. Every command also
// takes --data-dir and --collection, so they work before the command or after it.
func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.dataDir, "data-dir", a.dataDir, "")
	fs.StringVar(&a.collection, "collection", a.collection, "")
	return fs
}

// noWords parses a command that takes flags only.
func (a *app) noWords(name string, args []string) error {
	words, err := parse(a.flags(name), args)
	if err == nil && len(words) > 0 {
		return usagef("%s takes no words after it", name)
	}
	return err
}

// parse reads a command's flags and returns the other words. Flags may come before or after the
// words, since people type them both ways.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var words []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, usageError{err.Error()}
		}
		if fs.NArg() == 0 {
			return words, nil
		}
		words = append(words, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// opened is the data folder, the database and the rulebook, ready to use.
type opened struct {
	found datadir.Found
	db    *store.DB
	core  *core.Service
}

func (o *opened) close() { _ = o.db.Close() }

// open finds the data folder and opens its database. It never makes either: a folder or database
// that is not there is an error that says what to do.
func (a *app) open(ctx context.Context) (*opened, error) {
	found, err := a.resolve()
	if err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, found.DB())
	if errors.Is(err, store.ErrNoDatabase) && a.collection != "" {
		return nil, errNoCollection(a.collection)
	}
	if errors.Is(err, store.ErrNoDatabase) {
		return nil, fmt.Errorf("the data folder %s (from %s) has no database in it. To start an empty rolodex there: rolly init --data-dir %s. To put a backup back: rolly restore <backup.zip> --data-dir %s", found.Dir, found.From, found.Dir, found.Dir)
	}
	if err != nil {
		return nil, err
	}
	a.sayUpgrade(db)
	svc := core.New(db, found.Photos())
	svc.Now = a.now
	return &opened{found: found, db: db, core: svc}, nil
}

func cmdVersion(_ context.Context, a *app, args []string) error {
	if err := a.noWords("version", args); err != nil {
		return err
	}
	a.out("rolly %s (database version %d)\n", version, store.SchemaVersion())
	return nil
}

// cmdLicenses prints rolly's own licence, then the licences of the libraries, typefaces and sorting
// table built into it. The text is part of the program, so every copy can show it.
func cmdLicenses(_ context.Context, a *app, args []string) error {
	if err := a.noWords("licenses", args); err != nil {
		return err
	}
	a.out("rolly is free software under the MIT licence. Its licence comes first, then the licences of what it carries.\n\n%s\n%s", rolly.License, rolly.ThirdPartyNotices)
	return nil
}

// plural writes "1 person" or "3 people".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
