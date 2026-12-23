package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/agentic-incubator/rolly/internal/backup"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/enrich"
	"github.com/agentic-incubator/rolly/internal/hunter"
)

// cmdEnrich fills gaps with Hunter.io (ADR-008). Looking up many people needs --yes, so nothing is
// sent by a slip of the keyboard.
func cmdEnrich(ctx context.Context, a *app, args []string) error {
	fs := a.flags("enrich")
	want := fs.String("want", "role,emails,company", "")
	view := fs.String("view", "", "")
	details := fs.String("details", "", "")
	company := fs.String("company", "", "")
	domain := fs.String("domain", "", "")
	everyone := fs.Bool("everyone", false, "")
	dry := fs.Bool("dry-run", false, "")
	yes := fs.Bool("yes", false, "")
	resume := fs.Bool("resume", false, "")
	undo := fs.Bool("undo", false, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	who := enrich.Who{View: *view, Details: *details}
	many := *everyone || *view != "" || *details != ""
	if len(words) == 1 {
		who.ID = words[0]
	}
	if !*resume && !*undo && (len(words) > 1 || (len(words) == 1) == many) {
		return usagef("say who: one id, or --view <view>, --details <which> or --everyone")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	s := &enrich.Service{Core: o.core, Keys: hunter.Keys{Dir: o.found.Dir, Env: a.env.Getenv(hunter.KeyVariable)}, Now: a.now,
		Backup: func(ctx context.Context) error {
			_, err := backup.Create(ctx, o.db, o.found.Photos(), o.found.Backups(), a.now())
			return err
		}}
	if *resume || *undo {
		last, err := s.Report(ctx, 0)
		if err != nil {
			return err
		}
		if last == nil {
			return fmt.Errorf("there is no run to work with")
		}
		if *undo {
			undone, kept, err := o.core.UndoRun(ctx, core.Owner, last.ID)
			if err != nil {
				return err
			}
			a.out("Took back what was filled for %s. %d kept because they had changed since.\n", plural(undone, "person", "people"), kept)
			return o.core.SetRun(ctx, core.Owner, last.ID, core.RunClosed, "")
		}
		if err := s.Resume(ctx, last.ID); err != nil {
			return err
		}
		return work(ctx, a, s, a.where(o.found), last.ID, enrich.Hints{})
	}
	var fields []string
	for _, f := range strings.Split(*want, ",") {
		if f = strings.TrimSpace(f); f == "email" || f == "phone" {
			f += "s"
		}
		if f != "" {
			fields = append(fields, f)
		}
	}
	people, err := s.People(ctx, who)
	if err != nil {
		return err
	}
	hints := enrich.Hints{Company: *company, Domain: *domain}
	p, err := s.Preview(ctx, people, fields, hints)
	if err != nil {
		return err
	}
	a.out("%s chosen, %d can be looked up, at most %g credits (one run may use %g).\n", plural(p.Chosen, "person", "people"), p.Ready, round(p.Most), p.Limit)
	for _, skip := range p.Skipped {
		a.out("  left out: %d, %s\n", skip.Count, skip.Why)
	}
	switch {
	case *dry:
		a.out("Nothing was sent.\n")
		return nil
	case p.Ready == 0:
		return nil
	case who.ID == "" && !*yes:
		a.out("Nothing was sent. Add --yes to send their details to Hunter.\n")
		return nil
	}
	id, err := s.Start(ctx, p.People, fields)
	if err != nil {
		return err
	}
	return work(ctx, a, s, a.where(o.found), id, hints)
}

func round(n float64) float64 { return float64(int(n*10+0.5)) / 10 }

// work does a run and says how it went. Ctrl+C stops it and keeps its place.
func work(ctx context.Context, a *app, s *enrich.Service, again string, id int64, hints enrich.Hints) error {
	if err := s.Work(ctx, id, hints); err != nil {
		return err
	}
	r, err := s.Report(context.WithoutCancel(ctx), id)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, line := range r.Lines {
		counts[line.State]++
		switch {
		case line.State == core.ItemFound && line.Hunter != nil:
			a.out("  %s: filled %s", line.Name, orNone(line.Hunter.Filled))
			for _, say := range line.Hunter.Says {
				a.out("; waiting for you: %s %s", say.Field, say.Value)
			}
			a.out("\n")
		case line.Detail != "":
			a.out("  %s: %s\n", line.Name, line.Detail)
		}
	}
	a.out("Found %d, nothing for %d, failed %d, left to do %d. Credits counted: %g.\n",
		counts[core.ItemFound], counts[core.ItemNothing]+counts[core.ItemBlocked], counts[core.ItemFailed], counts[core.ItemWaiting], round(r.Spent))
	if r.State == core.RunPaused {
		a.out("Stopped: %s Carry on with `rolly enrich --resume%s`.\n", r.Note, again)
	}
	return nil
}

func orNone(fields []string) string {
	if len(fields) == 0 {
		return "nothing yet"
	}
	return strings.Join(fields, ", ")
}
