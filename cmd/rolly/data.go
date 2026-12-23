package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/intake"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
)

// maxImportBytes is the largest single file an import reads. A connections file or a photos file of
// a few thousand people is a few megabytes.
const maxImportBytes = 256 << 20

func readFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("the file %s cannot be read: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder, not a file", path)
	}
	if info.Size() > maxImportBytes {
		return nil, fmt.Errorf("%s is %d MB, which is larger than rolly will read (%d MB)", path, info.Size()>>20, maxImportBytes>>20)
	}
	return os.ReadFile(path)
}

// cmdImport brings data in. Before anything changes it saves a backup, because an import cannot be
// undone from the change journal.
func cmdImport(ctx context.Context, a *app, args []string) error {
	if len(args) == 0 {
		return usagef("say what to import: page, linkedin or photos")
	}
	kind := args[0]
	fs := a.flags("import " + kind)
	marks := fs.String("marks", core.MarksFirst, "")
	words, err := parse(fs, args[1:])
	if err != nil {
		return err
	}
	if kind != "page" && kind != "linkedin" && kind != "photos" {
		return usagef("rolly can import page, linkedin or photos, not %q", kind)
	}
	if len(words) != 1 {
		return usagef("import %s takes one path", kind)
	}
	if *marks != core.MarksFirst && *marks != core.MarksSkip && *marks != core.MarksReplace {
		return usagef("--marks must be first, skip or replace, not %q", *marks)
	}
	path := a.env.Abs(words[0])

	// Read and check the input before touching the data folder.
	var (
		exp    *pagedata.Export
		text   []byte
		photos []pagedata.Photo
		copies = []string{path}
	)
	switch kind {
	case "page":
		if exp, err = pagedata.Load(path); err != nil {
			return err
		}
		copies = nil
		for _, name := range []string{pagedata.ContactsFile, pagedata.PageFile, pagedata.MarksFile, pagedata.LinkedInFile, pagedata.PhotosFile} {
			copies = append(copies, filepath.Join(path, name))
		}
	case "linkedin":
		if text, err = readFile(path); err != nil {
			return err
		}
		if err := core.CheckLinkedIn(string(text)); err != nil { // a wrong file is turned away before a backup is made
			return err
		}
	case "photos":
		if text, err = readFile(path); err != nil {
			return err
		}
		if photos, err = pagedata.ParsePhotos(text); err != nil {
			return fmt.Errorf("%s is not a photos file: %w", path, err)
		}
	}

	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	res, err := intake.Run(ctx, o.db, intake.Folders{Photos: o.found.Photos(), Backups: o.found.Backups(), Imports: o.found.Imports()}, a.now(), kind,
		func() (core.ImportSummary, error) {
			switch kind {
			case "page":
				return o.core.ImportPage(ctx, exp, *marks)
			case "linkedin":
				return o.core.ImportLinkedIn(ctx, filepath.Base(path), string(text))
			}
			return o.core.ImportPhotos(ctx, filepath.Base(path), photos)
		}, intake.Files(copies...))
	if res.Backup != "" {
		a.out("Saved a backup first: %s\n", res.Backup)
	}
	if err != nil {
		return err
	}
	sum, kept := res.Summary, res.Kept
	m, err := o.core.Meta(ctx)
	if err != nil {
		return err
	}
	printSummary(a, m, sum)
	a.out("A copy of what was read is in %s.\n", kept)
	return nil
}

func printSummary(a *app, m *meta.Meta, s core.ImportSummary) {
	a.out("\nImported %s.\n", s.Kind)
	if s.ContactsInFile > 0 {
		a.out("  Contacts: %d in the file. %d new, %d already here and brought up to date.\n", s.ContactsInFile, s.ContactsAdded, s.ContactsUpdated)
	}
	if s.ContactsNotInFile > 0 {
		a.out("  %s from an earlier import %s not in this file. They were kept.\n", plural(s.ContactsNotInFile, "contact", "contacts"), isAre(s.ContactsNotInFile))
	}
	if s.LinkedInTotal > 0 {
		a.out("  LinkedIn: %d connections in all (%d new, %d already here). %d are people in your contact list; %d are known only from LinkedIn.\n",
			s.LinkedInTotal, s.LinkedInAdded, s.LinkedInUpdated, s.LinkedInMatched, s.LinkedInAlone)
	}
	if s.LinkedInRedacted > 0 {
		a.out("  %d rows in the file have no name (LinkedIn withholds them) and were skipped.\n", s.LinkedInRedacted)
	}
	if s.LinkedInHeld > 0 {
		a.out("  %s now %s someone in your contact list but %s left as a separate person, because you have notes on them. Merge them on the screen: run rolly serve, then press Merge….\n",
			plural(s.LinkedInHeld, "connection", "connections"), matches(s.LinkedInHeld), wasWere(s.LinkedInHeld))
	}
	if s.MarksInFile > 0 {
		a.out("  Your marks: brought in for %s (%s, %s, %s you added by hand, %s of your own).\n", plural(s.MarksImported, "person", "people"),
			plural(s.Interactions, "history entry", "history entries"), plural(s.Merges, "merge", "merges"), plural(s.PeopleByOwner, "person", "people"), plural(s.OwnPhotos, "photo", "photos"))
	}
	if s.MarksKept > 0 {
		a.out("  %s already had your marks in rolly. Those were kept, and the file's were not used for them.\n", plural(s.MarksKept, "person", "people"))
	}
	if s.MarksOrphaned > 0 {
		a.out("  Marks for %s could not be placed, because no contact has that id: %s%s. They were not imported; they are still in the file.\n",
			plural(s.MarksOrphaned, "id", "ids"), strings.Join(s.OrphanIDs, ", "), more(s.MarksOrphaned, len(s.OrphanIDs)))
	}
	if s.PhotosInFile > 0 {
		a.out("  Photos: %d stored, %d skipped as not a usable picture.\n", s.PhotosStored, s.PhotosSkipped)
	}
	lists := make([]string, 0, len(s.ChoicesAdded))
	for list := range s.ChoicesAdded {
		lists = append(lists, list)
	}
	sort.Strings(lists)
	for _, list := range lists {
		a.out("  New in the list %q: %s.\n", m.Vocab(list).Label, strings.Join(s.ChoicesAdded[list], ", "))
	}
	for _, n := range s.Notes {
		a.out("  Note: %s\n", n)
	}
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func wasWere(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

func matches(n int) string {
	if n == 1 {
		return "matches"
	}
	return "match"
}

func more(total, listed int) string {
	if total > listed {
		return fmt.Sprintf(" and %d more", total-listed)
	}
	return ""
}

// cmdFind looks people up by keyword, and by the same filters and sort orders the list in the browser
// has.
func cmdFind(ctx context.Context, a *app, args []string) error {
	fs := a.flags("find")
	var (
		opt core.FindOptions
		q   core.ListQuery
	)
	fs.BoolVar(&opt.IncludeStaff, "staff", false, "")
	fs.BoolVar(&opt.IncludeHidden, "hidden", false, "")
	fs.IntVar(&opt.Limit, "limit", 25, "")
	fs.IntVar(&opt.Offset, "offset", 0, "")
	fs.StringVar(&q.View, "view", "", "")
	fs.StringVar(&q.Details, "details", "", "")
	fs.StringVar(&q.Sort, "sort", "", "")
	fs.BoolVar(&q.Reverse, "reverse", false, "")
	fs.Func("source", "", func(v string) error { q.Sources = append(q.Sources, v); return nil })
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if opt.Limit < 1 || opt.Limit > core.MaxFind {
		return usagef("--limit must be between 1 and %d", core.MaxFind)
	}
	if opt.Offset < 0 {
		return usagef("--offset cannot be less than 0")
	}
	filtered := q.View != "" || q.Details != "" || q.Sort != "" || q.Reverse || len(q.Sources) > 0
	if filtered && opt.IncludeHidden {
		return usagef("--hidden cannot be used with --view, --details, --source or --sort. To see hidden people that way, use --view hidden")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	m, err := o.core.Meta(ctx)
	if err != nil {
		return err
	}
	var (
		people []*core.Contact
		total  int
		list   *core.ListResult
	)
	if filtered {
		// A source may be named by its key, its label or its short label.
		for i, name := range q.Sources {
			for _, src := range m.Vocab(meta.VocabSource).Options {
				if name == src.Label || name == src.Short {
					q.Sources[i] = src.Key
				}
			}
		}
		q.Search, q.IncludeStaff, q.Limit, q.Offset = strings.Join(words, " "), opt.IncludeStaff, opt.Limit, opt.Offset
		if list, err = o.core.List(ctx, q); err != nil {
			return err
		}
		people, total = list.Contacts, list.Total
	} else if people, total, err = o.core.Find(ctx, strings.Join(words, " "), opt); err != nil {
		return err
	}
	if *asJSON {
		if people == nil {
			people = []*core.Contact{}
		}
		out := map[string]any{"total": total, "people": people}
		if list != nil {
			out["rows"], out["stats"] = list.Rows, list.Stats
		}
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	for _, p := range people {
		var where []string
		for _, mem := range p.Memberships {
			if src, ok := m.Option(meta.VocabSource, mem.Source); ok && !contains(where, src.ShortLabel()) {
				where = append(where, src.ShortLabel())
			}
		}
		parts := []string{p.Name()}
		for _, extra := range []string{firstOf(p.List(meta.FieldEmails)), p.Str(meta.FieldRole), p.Str(meta.FieldCompany), strings.Join(where, " + ")} {
			if extra != "" {
				parts = append(parts, extra)
			}
		}
		a.out("%-12s %s\n", p.ID, strings.Join(parts, " · "))
	}
	switch {
	case total == 0:
		a.out("No one matches.\n")
	case total > len(people):
		a.out("\nShowing %d of %d, starting after the first %d. Add words to narrow it, raise --limit (up to %d), or move on with --offset.\n", len(people), total, opt.Offset, core.MaxFind)
	default:
		a.out("\n%s.\n", plural(total, "match", "matches"))
	}
	return nil
}

func firstOf(items []string) string {
	if len(items) > 0 {
		return items[0]
	}
	return ""
}

func contains(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

// cmdMeta shows the lists, fields and views that drive the screens and the agent tools.
func cmdMeta(ctx context.Context, a *app, args []string) error {
	if len(args) == 0 {
		return usagef("say which: meta show, meta source or meta set")
	}
	switch args[0] {
	case "show":
	case "source":
		return cmdMetaSource(ctx, a, args[1:])
	case "set":
		return cmdMetaSet(ctx, a, args[1:])
	default:
		return usagef("there is no meta command %q. The meta commands are show, source and set", args[0])
	}
	fs := a.flags("meta show")
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args[1:])
	if err != nil {
		return err
	}
	if len(words) > 0 {
		return usagef("meta show takes no words after it")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	m, err := o.core.Meta(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(m)
	}
	keys := make([]string, 0, len(m.Vocabs))
	for k := range m.Vocabs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	a.out("Lists\n")
	for _, k := range keys {
		v := m.Vocabs[k]
		a.out("  %s (%s)\n", v.Label, v.Key)
		for _, o := range v.Options {
			var notes []string
			for name, val := range o.Meaning {
				if b, isFlag := val.(bool); isFlag && b {
					notes = append(notes, name)
				} else if !isFlag {
					notes = append(notes, fmt.Sprintf("%s=%v", name, val))
				}
			}
			sort.Strings(notes)
			if !o.Active {
				notes = append(notes, "switched off")
			}
			line := fmt.Sprintf("    %-22s %s", o.Key, o.Label)
			if len(notes) > 0 {
				line += "  [" + strings.Join(notes, ", ") + "]"
			}
			a.out("%s\n", line)
		}
	}
	a.out("\nFields\n")
	for _, f := range m.Fields {
		extra := ""
		if f.VocabKey != "" {
			extra = ", from the list " + f.VocabKey
		}
		a.out("  %-22s %s (%s%s; agents: %s)\n", f.Key, f.Label, f.Type, extra, f.AgentAccess)
	}
	a.out("\nViews\n")
	for _, v := range m.Views {
		a.out("  %-22s %s\n", v.Key, v.Label)
	}
	return nil
}

// cmdMetaSource sets how one source is shown and whether it counts as a core source. What is typed
// here goes into the database, never into rolly's code.
func cmdMetaSource(ctx context.Context, a *app, args []string) error {
	fs := a.flags("meta source")
	short := fs.String("short", "", "")
	coreFlag := fs.String("core", "", "")
	position := fs.Int("position", 0, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) != 1 {
		return usagef("meta source takes one source: its name in quotes, or its key from `rolly meta show`")
	}
	var ch core.OptionChange
	move := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "short":
			ch.Short = short
		case "position":
			move = true
		}
	})
	switch *coreFlag {
	case "":
	case "yes":
		ch.Flags = map[string]bool{meta.FlagCore: true}
	case "no":
		ch.Flags = map[string]bool{meta.FlagCore: false}
	default:
		return usagef("--core must be yes or no")
	}
	if ch.Short == nil && ch.Flags == nil && !move {
		return usagef("say what to change: --short <label>, --core yes, --core no or --position <place in the list>")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	if move {
		if err := o.core.MoveOption(ctx, core.Owner, meta.VocabSource, words[0], *position); err != nil {
			return err
		}
	}
	// With nothing else to change this only reads the source back.
	opt, err := o.core.SetOption(ctx, core.Owner, meta.VocabSource, words[0], ch)
	if err != nil {
		return err
	}
	is := "is not"
	if opt.Flag(meta.FlagCore) {
		is = "is"
	}
	a.out("%s is now shown as %q and %s a core source.\n", opt.Label, opt.ShortLabel(), is)
	if move {
		m, err := o.core.Meta(ctx)
		if err != nil {
			return err
		}
		var labels []string
		for _, src := range m.Vocab(meta.VocabSource).Options {
			labels = append(labels, src.ShortLabel())
		}
		a.out("The sources are now in this order: %s.\n", strings.Join(labels, ", "))
	}
	return nil
}

// cmdMetaSet changes one setting, such as the owner's name.
func cmdMetaSet(ctx context.Context, a *app, args []string) error {
	words, err := parse(a.flags("meta set"), args)
	if err != nil {
		return err
	}
	if len(words) != 2 {
		return usagef("meta set takes a setting and its new value, in quotes if it has spaces")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	if err := o.core.SetSetting(ctx, core.Owner, words[0], words[1]); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			m, metaErr := o.core.Meta(ctx)
			if metaErr != nil {
				return err
			}
			keys := make([]string, 0, len(m.Settings))
			for k := range m.Settings {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return fmt.Errorf("%w. The settings are: %s", err, strings.Join(keys, ", "))
		}
		return err
	}
	a.out("The setting %s is now %q.\n", words[0], words[1])
	return nil
}
