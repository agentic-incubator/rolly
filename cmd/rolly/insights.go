package main

import (
	"context"
	"encoding/json"
	"strings"
	"text/tabwriter"

	"github.com/agentic-incubator/rolly/internal/core"
)

// cmdInsights prints one pattern report, or says which reports there are.
func cmdInsights(ctx context.Context, a *app, args []string) error {
	fs := a.flags("insights")
	limit := fs.Int("limit", core.ReportPageSize, "")
	offset := fs.Int("offset", 0, "")
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *limit < 1 || *limit > core.ReportMaxPageSize {
		return usagef("--limit must be between 1 and %d", core.ReportMaxPageSize)
	}
	if *offset < 0 {
		return usagef("--offset cannot be less than 0")
	}
	if len(words) > 1 {
		return usagef("insights takes one report at a time. Run `rolly insights` to see their names")
	}
	if len(words) == 0 {
		if *asJSON {
			enc := json.NewEncoder(a.stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{"reports": core.Reports()})
		}
		a.out("The pattern reports. Run `rolly insights <name>` to read one.\n\n")
		for _, r := range core.Reports() {
			a.out("  %-14s %s\n", r.Key, r.Title)
			a.out("  %-14s %s\n\n", "", r.About)
		}
		return nil
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	r, err := o.core.Report(ctx, core.Owner, words[0], *offset, *limit)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	a.out("%s (worked out for %s)\n%s\n\n", r.Title, r.Today, r.About)
	if r.Note != "" {
		a.out("%s\n", r.Note)
	}
	if len(r.Rows) == 0 {
		return nil
	}
	tw := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	line := func(cells []string) {
		_, _ = tw.Write([]byte(strings.Join(cells, "\t") + "\n"))
	}
	line(r.Columns)
	for _, row := range r.Rows {
		// A cell is one line of text: a tab or a line break in a name would shift the columns.
		cells := make([]string, len(row.Cells))
		for i, c := range row.Cells {
			cells[i] = strings.Join(strings.Fields(c), " ")
		}
		line(cells)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	a.out("\n%d of %d shown.", len(r.Rows), r.Total)
	if r.NextOffset > 0 {
		a.out(" For the next ones: rolly insights %s --offset %d", r.Key, r.NextOffset)
	}
	a.out("\n")
	return nil
}
