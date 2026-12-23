package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/agentic-incubator/rolly/internal/core"
)

// cmdEmbed makes or refreshes the index that meaning-based search reads, or says where it stands.
func cmdEmbed(ctx context.Context, a *app, args []string) error {
	fs := a.flags("embed")
	status := fs.Bool("status", false, "")
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) != 0 {
		return usagef("embed takes no words. Run `rolly embed` to make the index, or `rolly embed --status` to see where it stands")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	if *status {
		st, err := o.core.MeaningStatus(ctx, core.Owner)
		if err != nil {
			return err
		}
		if *asJSON {
			enc := json.NewEncoder(a.stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(st)
		}
		a.out("Engine: %s\n", st.Engine)
		if st.On {
			a.out("People who can be indexed: %d\n  in the index and up to date: %d\n  new or changed since: %d\nPeople with nothing to go on but a name: %d\n", st.People, st.Indexed, st.Waiting, st.Thin)
		}
		a.out("\n%s\n", st.Next)
		return nil
	}
	last := -1
	res, err := o.core.IndexMeaning(ctx, core.Owner, func(done, total int) {
		if !*asJSON && total > 0 && done != last {
			last = done
			_, _ = fmt.Fprintf(a.stderr, "  %d of %d\n", done, total)
		}
	})
	if err != nil {
		if res != nil && res.Made > 0 {
			_, _ = fmt.Fprintf(a.stderr, "%d vectors were saved before this stopped. Run `rolly embed%s` again to carry on.\n", res.Made, a.where(o.found))
		}
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	a.out("The index is up to date, made with %s.\n  made or made again: %d\n  already good: %d\n  dropped (hidden or merged away): %d\n  nothing to go on but a name: %d\n",
		res.Engine, res.Made, res.Kept, res.Removed, res.Thin)
	return nil
}

// cmdSimilar finds people by meaning: like one person, or like some words.
func cmdSimilar(ctx context.Context, a *app, args []string) error {
	fs := a.flags("similar")
	var q core.SimilarQuery
	fs.StringVar(&q.Text, "to", "", "")
	fs.IntVar(&q.Limit, "limit", core.MeaningPageSize, "")
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if q.Limit < 1 || q.Limit > core.MeaningMaxPeople {
		return usagef("--limit must be between 1 and %d", core.MeaningMaxPeople)
	}
	switch {
	case q.Text != "" && len(words) > 0, q.Text == "" && len(words) != 1:
		return usagef("similar takes one id (people like that person) or --to \"some words\" (people who match them)")
	case len(words) == 1:
		q.ContactID = words[0]
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	r, err := o.core.Similar(ctx, core.Owner, q)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	if r.LikeID != "" {
		a.out("People most like %s (%s), out of %d in the index.\n", r.LikeName, r.LikeID, r.Indexed)
	} else {
		a.out("People closest in meaning to %q, out of %d in the index.\n", r.Text, r.Indexed)
	}
	a.out("%s\n\n", r.About)
	tw := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	tidy := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	_, _ = fmt.Fprintln(tw, "Score\tId\tName\tRole\tCompany")
	for _, p := range r.People {
		_, _ = fmt.Fprintf(tw, "%.2f\t%s\t%s\t%s\t%s\n", p.Score, p.ID, tidy(p.Name), tidy(p.Role), tidy(p.Company))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	a.out("\nFound with %s.\n", r.Engine)
	return nil
}
