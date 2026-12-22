// Package demo fills a rolodex with made-up people, so the screens can be tried, tested and
// photographed without anyone's real details. Nobody here exists: the names are invented and every
// address is at example.com, example.org or example.net.
package demo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// The made-up sources. The first two are marked as core sources, as an owner would mark theirs.
const (
	Guild  = "Example Guild"
	Cohort = "Sample Cohort"
	Circle = "Demo Circle"
)

type m = map[string]any

func src(name string, cohort any, where []string, posts int, last any) []any {
	return []any{name, cohort, where, posts, last}
}

// square makes a small plain picture to stand in for a photo.
func square(r, g, b uint8) string {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for i := range 24 * 24 {
		img.Set(i%24, i/24, color.RGBA{R: r, G: g, B: b, A: 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

var firstNames = []string{"Ana", "Ben", "Cara", "Dov", "Edda", "Finn", "Gia", "Hale", "Ines", "Jude", "Kit", "Lux"}
var lastNames = []string{"Almond", "Birch", "Cedar", "Dune", "Ember"}

func people() []m {
	list := []m{
		{"id": "d01", "n": "Ada Example", "e": []string{"ada@example.com"}, "x": []string{"ada.alt@example.org"}, "c": "Example Co", "r": "Founder",
			"l": "Springfield", "d": "ada#0001", "k": []string{"https://www.linkedin.com/in/ada-example/", "https://example.com/ada", "notalink:ada"},
			"v": []string{"Replied to your post about onboarding", "Shared a template in the forum"}, "w": 1,
			"p": []any{src(Guild, "Round 2", []string{"forum", "roster"}, 12, "2026-11-30"), src(Cohort, "A", []string{"roster"}, 0, nil)}},
		{"id": "d02", "n": "Dr. Bram Sample, PhD", "e": []string{"bram@example.org"}, "c": "Sample Labs", "r": "Research lead", "l": "Shelbyville", "w": 2,
			"v": []string{"Posted 4 times in the forum"}, "p": []any{src(Guild, "Round 1", []string{"forum"}, 4, "2026-10-02")}},
		{"id": "d03", "n": "Cleo Demo", "d": "cleo.demo", "w": 3, "p": []any{src(Circle, nil, []string{"roster"}, 0, nil)}},
		{"id": "d04", "n": "Dov Placeholder", "w": 3, "p": []any{src(Cohort, "B", []string{"roster"}, 0, nil)}},
		{"id": "d05", "n": "Sam Steward", "e": []string{"sam@example.com"}, "r": "Community manager", "s": Guild, "w": 2,
			"p": []any{src(Guild, nil, []string{"forum", "roster"}, 40, "2026-12-01")}},
		{"id": "d06", "n": "Eli Madeup", "e": []string{"eli@example.com"}, "c": "Madeup Works", "w": 3, "p": []any{src(Guild, "Round 2", []string{"roster"}, 0, nil)}},
		{"id": "d07", "n": "Éli Madeup", "r": "Designer", "w": 3, "p": []any{src(Cohort, "A", []string{"roster"}, 0, nil)}},
		{"id": "d08", "n": "Fay Imagined", "e": []string{"fay@example.net"}, "w": 2, "p": []any{src(Guild, "Round 1", []string{"forum"}, 2, "2026-09-12")}},
		{"id": "d09", "n": "Faye I.", "e": []string{"fay@example.net"}, "c": "Imagined Ltd", "w": 3, "p": []any{src(Circle, nil, []string{"roster"}, 0, nil)}},
		{"id": "d10", "n": "Gus Hidden", "e": []string{"gus@example.com"}, "w": 3, "p": []any{src(Cohort, "B", []string{"roster"}, 0, nil)}},
		{"id": "d11", "n": "Hana Original", "e": []string{"hana@example.com"}, "r": "Analyst", "w": 3, "p": []any{src(Guild, "Round 2", []string{"roster"}, 0, nil)}},
		{"id": "d12", "n": "Ivo Subscribed", "e": []string{"ivo@example.com"}, "c": "Fictive GmbH", "w": 1, "v": []string{"Thanked you in a thread"},
			"p": []any{src(Guild, "Round 1", []string{"forum"}, 6, "2026-08-20"), src(Cohort, "A", []string{"roster"}, 0, nil)}},
		{"id": "d13", "n": "Jo Invited", "e": []string{"jo@example.com"}, "w": 2, "p": []any{src(Cohort, "B", []string{"roster"}, 1, "2026-07-01")}},
		{"id": "d14", "n": "Kai Declined", "e": []string{"kai@example.com"}, "w": 3, "p": []any{src(Circle, nil, []string{"roster"}, 0, nil)}},
		{"id": "d15", "n": "Lena Keeper", "e": []string{"lena@example.com"}, "c": "Keeper & Co", "r": "Partner", "w": 1, "v": []string{"Asked you a question in the forum"},
			"k": []string{"https://www.linkedin.com/in/lena-keeper/"}, "p": []any{src(Guild, "Round 2", []string{"forum"}, 3, "2026-11-01")}},
		{"id": "d16", "n": "Lena K.", "e": []string{"lena.k@example.org"}, "l": "Capital City", "w": 3, "p": []any{src(Circle, nil, []string{"roster"}, 0, nil)}},
		{"id": "d17", "n": "Mo Tidied", "e": []string{"mo@example.com"}, "m": []string{"Mo T.", "Maurice Tidied"}, "w": 3,
			"p": []any{src(Cohort, "A", []string{"roster"}, 0, nil)}},
		{"id": "d18", "n": "Zoë Fictive (she/her)", "e": []string{"zoe@example.com"}, "r": "Writer", "w": 2, "p": []any{src(Guild, "Round 1", []string{"forum"}, 1, "2026-06-15")}},
		{"id": "d19", "n": "Åsa Notreal", "c": "Notreal AB", "w": 3, "p": []any{src(Cohort, "B", []string{"roster"}, 0, nil)}},
		{"id": "d20", "n": "Mr Nils Warm", "e": []string{"nils@example.com"}, "c": "Warm Bros", "r": "Owner", "w": 3,
			"p": []any{src(Guild, "Round 2", []string{"roster"}, 0, nil), src(Cohort, "A", []string{"roster"}, 0, nil)}},
	}
	n := 0
	for _, last := range lastNames {
		for _, first := range firstNames {
			n++
			p := m{"id": fmt.Sprintf("g%02d", n), "n": first + " " + last, "w": 3, "p": []any{src(Cohort, []string{"A", "B", "C"}[n%3], []string{"roster"}, 0, nil)}}
			if n%2 == 0 {
				p["e"] = []string{fmt.Sprintf("%s.%s@example.com", pagerules.Lower(first), pagerules.Lower(last))}
			}
			if n%3 == 0 {
				p["c"] = last + " Partners"
			}
			if n%4 == 0 {
				p["r"] = []string{"Coach", "Engineer", "Teacher", "Editor"}[(n/4)%4]
			}
			list = append(list, p)
		}
	}
	return list
}

func entry(id, date, kind, text string, at int64) m {
	return m{"id": id, "date": date, "type": kind, "text": text, "at": at}
}

func marks() m {
	return m{
		"d01": m{"close": "Warm", "status": "Replied", "channels": []string{"Email", "Call"}, "note": "Wants an intro to a book editor.\nTwo kids, runs on weekends.",
			"log":       []any{entry("l1", "2026-12-02", "Call", "Talked through the launch plan", 1796200000000), entry("l2", "2026-10-11", "Meetup", "Coffee after the workshop", 1791700000000)},
			"updatedAt": 1796200000000},
		"d02": m{"close": "Acquaintance", "log": []any{entry("l3", "2026-09-01", "Email", "Sent the paper they asked for", 1788200000000)}},
		"d10": m{"hidden": true},
		"d11": m{"edit": m{"n": "Hana Corrected", "e": []string{"hana@example.com", "hana.new@example.org"}, "r": "Senior analyst", "c": "Corrected Inc", "l": nil, "d": nil, "k": []string{},
			"p": []any{m{"name": Guild, "cohort": "Round 2", "where": []string{"roster"}, "posts": 0, "last": nil}}}},
		"d12": m{"close": "Close", "status": "Opted in", "channels": []string{"Slack"}, "log": []any{entry("l4", "2026-08-25", "Slack DM", "Said yes to the newsletter", 1787600000000)}},
		"d13": m{"close": "Warm", "status": "Invited to newsletter", "log": []any{entry("l5", "2026-07-05", "Intro", "Invited to the newsletter", 1783200000000)}},
		"d14": m{"close": "Warm", "status": "Declined"},
		"d15": m{"close": "Warm", "note": "Met at the spring meetup.", "channels": []string{"In person"}, "photo": square(36, 87, 197),
			"log": []any{entry("l6", "2026-05-03", "In person", "Met at the spring meetup", 1777800000000)}},
		"d16": m{"close": "Close", "note": "Prefers a call to email.", "channels": []string{"Call"}, "log": []any{entry("l7", "2026-06-10", "Call", "Quick catch-up", 1781100000000)}},
		"d20": m{"close": "Trusted"},
		"u1demo": m{"edit": m{"isNew": true, "n": "Una Handmade", "e": []string{"una@example.com"}, "c": "Handmade Studio", "p": []any{[]any{Circle, "2026", []string{"added by you"}, 0, nil}}},
			"close": "Acquaintance"},
	}
}

func linkedIn() []pagerules.Row {
	return []pagerules.Row{
		{"n": "Ada Example", "u": "https://www.linkedin.com/in/ada-example/", "e": "ada@example.com", "c": "Example Co", "r": "Founder", "d": "2024-03-04",
			"h": "Founder at Example Co. Helping teams ship.", "a": "I build small tools for small teams.\n\nAlways happy to talk about onboarding."},
		{"n": "Lena Keeper", "u": "https://www.linkedin.com/in/lena-keeper/", "c": "Keeper & Co", "d": "2025-01-20"},
		{"n": "Otto Onlylinked", "u": "https://www.linkedin.com/in/otto-onlylinked/", "c": "Solo LLC", "r": "Consultant", "l": "Ogdenville", "d": "2023-11-02", "h": "Independent consultant"},
		{"n": "Pia Onlylinked", "u": "https://www.linkedin.com/in/pia-onlylinked/", "e": "pia@example.org", "r": "Product manager", "d": "2026-02-14"},
		{"n": "Quin Onlylinked", "u": "https://www.linkedin.com/in/quin-onlylinked/", "d": "2022-06-30"},
	}
}

func photos() []any {
	return []any{
		m{"s": "d02", "u": square(180, 83, 9)},
		m{"s": "ada-example", "u": square(29, 122, 74)},
		m{"s": "d15", "u": square(120, 120, 120)}, // Lena has her own photo too, and that one wins
		m{"s": "otto-onlylinked", "u": square(163, 40, 59)},
	}
}

// Fill puts the made-up people into an empty rolodex. scratch is a folder Fill may write a few
// working files into; the caller removes it.
func Fill(ctx context.Context, s *core.Service, scratch string) error {
	files := map[string]any{
		pagedata.ContactsFile: people(),
		pagedata.MarksFile:    marks(),
		pagedata.LinkedInFile: []any{m{"n": 0, "rows": linkedIn()}},
		pagedata.PhotosFile:   []any{m{"n": 0, "items": photos()}},
	}
	for name, v := range files {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(scratch, name), raw, 0o600); err != nil {
			return err
		}
	}
	exp, err := pagedata.Load(scratch)
	if err != nil {
		return err
	}
	if _, err := s.ImportPage(ctx, exp, core.MarksFirst); err != nil {
		return err
	}
	guild, cohort := "Guild", "Cohort"
	for label, short := range map[string]*string{Guild: &guild, Cohort: &cohort} {
		if _, err := s.SetOption(ctx, core.Owner, meta.VocabSource, label, core.OptionChange{Short: short, Flags: map[string]bool{meta.FlagCore: true}}); err != nil {
			return err
		}
	}
	// The owner's sources come first and LinkedIn last, as on the page this replaces.
	mt, err := s.Meta(ctx)
	if err != nil {
		return err
	}
	if err := s.MoveOption(ctx, core.Owner, meta.VocabSource, meta.SourceLinkedInKey, len(mt.Vocab(meta.VocabSource).Options)); err != nil {
		return err
	}
	for key, value := range map[string]string{
		meta.SettingTitle:          "Example Rolodex",
		meta.SettingDescription:    "Made-up people from three made-up communities and a made-up LinkedIn file, in one list. It all stays on this computer.",
		meta.SettingOwnerName:      "Robin",
		meta.SettingNewsletterName: "Example Letter",
		meta.SettingSignupURL:      "https://example.com/letter",
	} {
		if err := s.SetSetting(ctx, core.Owner, key, value); err != nil {
			return err
		}
	}
	// Two records for the same person, merged: Lena K. is folded into Lena Keeper.
	if _, _, err = s.Merge(ctx, core.Owner, "d15", "d16"); err != nil {
		return err
	}
	if err := patterns(ctx, s); err != nil {
		return err
	}
	return filledByHunter(ctx, s)
}

// filledByHunter gives two people a made-up answer from Hunter, so the practice rolodex shows what
// filling gaps looks like. Nothing was asked of anyone.
func filledByHunter(ctx context.Context, s *core.Service) error {
	day := s.Now().In(s.Zone).Format("2006-01-02")
	for _, p := range []struct {
		id string
		in core.Enrichment
	}{
		{"g01", core.Enrichment{
			Fields: map[string]any{meta.FieldRole: "Product designer", meta.FieldCompany: "Example Studio", meta.FieldPhones: []any{"+1 555 0100"}},
			Lookup: core.Lookup{Date: day, Kind: "enrichment"},
		}},
		{"g03", core.Enrichment{
			Fields:  map[string]any{meta.FieldEmails: []any{"cara.at.work@example.org"}},
			Waiting: map[string]any{meta.FieldRole: "Head of programmes", meta.FieldLocation: "Leeds"},
			Lookup:  core.Lookup{Date: day, Kind: "email_finder", Score: 72, Email: "inferred"},
		}},
	} {
		if _, err := s.AddEnrichment(ctx, core.Owner, p.id, p.in); err != nil {
			return err
		}
	}
	return nil
}

// patterns gives four people a history with a shape, so that every pattern report has something to
// show. The days are counted back from today: a practice rolodex made next year still has someone
// who went quiet three months ago.
func patterns(ctx context.Context, s *core.Service) error {
	today := s.Now().In(s.Zone)
	type past struct {
		ago        int
		kind, text string
	}
	for _, p := range []struct {
		id, closeness string
		history       []past
	}{
		// Every two weeks, then nothing for eight: out of rhythm, but not yet cold.
		{"g03", "warm", []past{{100, "call", "Planned the spring workshop"}, {86, "email", "Sent the draft agenda"}, {72, "call", "Went through the budget"}, {58, "video_call", "Agreed the date"}}},
		// Once a month, then nothing since the summer: going cold.
		{"g06", "close", []past{{200, "in_person", "Lunch near the station"}, {170, "call", "Caught up on the move"}, {140, "whatsapp", "Shared holiday photos"}}},
		// Mostly you helping them.
		{"g09", "warm", []past{{40, "helped_them", "Read their grant application"}, {25, "helped_them", "Introduced them to a printer"}, {20, "they_helped_me", "Lent a projector"}, {12, "helped_them", "Checked their slides"}}},
		// Mostly them helping you.
		{"g12", "trusted", []past{{30, "they_helped_me", "Reviewed the newsletter"}, {9, "they_helped_me", "Covered a session"}}},
	} {
		if _, err := s.SetMine(ctx, core.Owner, p.id, meta.FieldCloseness, p.closeness); err != nil {
			return err
		}
		for _, h := range p.history {
			in := core.EntryInput{Date: today.AddDate(0, 0, -h.ago).Format("2006-01-02"), Type: h.kind, Text: h.text}
			if _, _, err := s.LogInteraction(ctx, core.Owner, p.id, in); err != nil {
				return err
			}
		}
	}
	return nil
}
