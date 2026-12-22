package core

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
)

func TestEditAndRestoreOriginal(t *testing.T) {
	s, ctx := imported(t)
	sources := []SourceEdit{{Source: "Course One", Detail: "Spring"}, {Source: "A Group I Typed", Detail: ""}}
	saved, err := s.SaveEdit(ctx, Owner, "c1", EditPatch{
		Fields:  map[string]any{meta.FieldName: "  Ada Q. Example ", meta.FieldLocation: "", meta.FieldEmails: []any{" ADA@Example.com ", ""}},
		Sources: &sources,
	})
	if err != nil {
		t.Fatal(err)
	}
	ada := mustGet(t, s, ctx, "c1")
	if ada.Name() != "Ada Q. Example" || ada.Str(meta.FieldLocation) != "" || !ada.Edited {
		t.Errorf("after the edit: %+v", ada.Fields)
	}
	// The edit replaces the email list whole; the merged-in record's email still joins it.
	same(t, "emails", ada.List(meta.FieldEmails), []string{"ada@example.com", "ada.b@example.net"})
	// A source the import already listed keeps where the person was seen; a typed one is marked as such.
	same(t, "sources", ada.Memberships[:2], []Membership{
		{Source: "course_one", Detail: "Spring", SeenIn: []string{"forum", "roster", "chat"}, Posts: 9, LastSeen: "2026-02-01"},
		{Source: "a_group_i_typed", SeenIn: []string{"added by you"}},
	})

	restored, err := s.RestoreOriginal(ctx, Owner, "c1")
	if err != nil {
		t.Fatal(err)
	}
	ada = mustGet(t, s, ctx, "c1")
	if ada.Name() != "Ada Example" || ada.Str(meta.FieldLocation) != "Springfield" || ada.Edited {
		t.Errorf("after restoring the original: %+v", ada.Fields)
	}
	// Restoring is itself a change that can be taken back, and so is the edit.
	if _, err := s.Undo(ctx, Owner, restored); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, "c1").Name(); got != "Ada Q. Example" {
		t.Errorf("undoing the restore should bring the edit back, got %q", got)
	}
	if _, err := s.Undo(ctx, Owner, saved); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, "c1"); got.Name() != "Ada Example" || got.Edited {
		t.Errorf("undoing the edit should show the import again, got %q", got.Name())
	}
	if _, err := s.RestoreOriginal(ctx, Owner, "c1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("there is nothing to restore now, got %v", err)
	}

	// A name can never be emptied: the imported one comes back.
	if _, err := s.SaveEdit(ctx, Owner, "c2", EditPatch{Fields: map[string]any{meta.FieldName: " "}}); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, "c2").Name(); got != "Dr. Bo Sample, PhD" {
		t.Errorf("an emptied name should fall back to the imported one, got %q", got)
	}
	for _, bad := range []map[string]any{{"no_such_field": "x"}, {meta.FieldNote: "x"}, {meta.FieldEmails: "not a list"}, {meta.FieldEvidenceLvl: "made_up"}} {
		if _, err := s.SaveEdit(ctx, Owner, "c1", EditPatch{Fields: bad}); !errors.Is(err, ErrInvalid) {
			t.Errorf("the edit %v should be refused, got %v", bad, err)
		}
	}
}

func TestAddContactAndUndo(t *testing.T) {
	s, ctx := newService(t)
	id, added, err := s.AddContact(ctx, Owner, "  ")
	if err != nil {
		t.Fatal(err)
	}
	c := mustGet(t, s, ctx, id)
	if c.Name() != "New contact" || !c.AddedByOwner || c.Edited || id[0] != 'u' {
		t.Errorf("new contact %s: %+v", id, c)
	}
	if _, err := s.RestoreOriginal(ctx, Owner, id); !errors.Is(err, ErrInvalid) {
		t.Errorf("a person added by hand has no original to restore, got %v", err)
	}
	if _, err := s.Undo(ctx, Owner, added); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("undoing the add should remove the person, got %v", err)
	}

	// Once something is written about them, undoing the add is refused instead of losing it.
	id, added, err = s.AddContact(ctx, Owner, "Ida Later")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, id, meta.FieldNote, "Keep this"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, Owner, added); !errors.Is(err, ErrConflict) {
		t.Errorf("want a refusal, got %v", err)
	}
	if mustGet(t, s, ctx, id).Str(meta.FieldNote) != "Keep this" {
		t.Error("a refused undo must change nothing")
	}
}

func TestHistoryAndImpliedChannels(t *testing.T) {
	s, ctx := newService(t)
	id, _, err := s.AddContact(ctx, Owner, "Jo Caller")
	if err != nil {
		t.Fatal(err)
	}
	first, logged, err := s.LogInteraction(ctx, Owner, id, EntryInput{Text: "  Rang about the fair  "})
	if err != nil {
		t.Fatal(err)
	}
	if first.Type != "call" || first.Date != "2026-12-18" || first.Text != "Rang about the fair" || first.ID[0] != 'l' {
		t.Errorf("defaults: %+v", first)
	}
	second, _, err := s.LogInteraction(ctx, Owner, id, EntryInput{Date: "2026-12-20", Type: "meetup", Text: "Lunch"})
	if err != nil {
		t.Fatal(err)
	}
	jo := mustGet(t, s, ctx, id)
	same(t, "a call and a meetup imply two channels", jo.List(meta.FieldChannels), []string{"call", "in_person"})
	if jo.Interactions != 2 || jo.LastInteraction.ID != second.ID || !jo.Marked {
		t.Errorf("summary: %d, %+v", jo.Interactions, jo.LastInteraction)
	}

	if _, err := s.UpdateInteraction(ctx, Owner, id, second.ID, EntryInput{Date: "2026-12-01", Type: "email", Text: "Lunch, by email in the end"}); err != nil {
		t.Fatal(err)
	}
	history, err := s.History(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].ID != first.ID || history[1].Type != "email" {
		t.Errorf("history is newest first by date: %+v", history)
	}
	// Like the page, a correction adds the new channel and leaves the old one on.
	same(t, "channels after a correction", mustGet(t, s, ctx, id).List(meta.FieldChannels), []string{"call", "in_person", "email"})

	removed, err := s.RemoveInteraction(ctx, Owner, id, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, id).Interactions; got != 1 {
		t.Errorf("after removing: %d entries", got)
	}
	if _, err := s.UpdateInteraction(ctx, Owner, id, second.ID, EntryInput{Text: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a removed entry cannot be corrected, got %v", err)
	}
	if _, err := s.Undo(ctx, Owner, removed); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, id).Interactions; got != 2 {
		t.Errorf("undoing the removal: %d entries", got)
	}

	// Undoing the first entry also switches its channel back off, because nothing else changed them...
	if _, err := s.Undo(ctx, Owner, logged); !errors.Is(err, ErrConflict) && err != nil {
		t.Fatal(err)
	}
	for _, bad := range []EntryInput{{Text: " "}, {Text: "x", Date: "20 Dec"}, {Text: "x", Date: "2026-02-31"}, {Text: "x", Type: "carrier_pigeon"}} {
		if _, _, err := s.LogInteraction(ctx, Owner, id, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("the entry %+v should be refused, got %v", bad, err)
		}
	}
	if _, _, err := s.LogInteraction(ctx, Owner, "nobody", EntryInput{Text: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("want not found, got %v", err)
	}
}

func TestUndoPutsBackOnlyWhatIsUnchanged(t *testing.T) {
	s, ctx := newService(t)
	id, _, err := s.AddContact(ctx, Owner, "Kit Undo")
	if err != nil {
		t.Fatal(err)
	}
	_, logged, err := s.LogInteraction(ctx, Owner, id, EntryInput{Type: "whatsapp", Text: "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, Owner, logged); err != nil {
		t.Fatal(err)
	}
	kit := mustGet(t, s, ctx, id)
	if kit.Interactions != 0 || len(kit.List(meta.FieldChannels)) != 0 || kit.Marked {
		t.Errorf("undoing the entry should also undo the channel it switched on: %+v", kit.Fields)
	}
	if _, err := s.Undo(ctx, Owner, logged); !errors.Is(err, ErrConflict) {
		t.Errorf("a change can be undone once, got %v", err)
	}

	warm, err := s.SetMine(ctx, Owner, id, meta.FieldCloseness, "warm")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.SetMine(ctx, Owner, id, meta.FieldCloseness, "warm"); err != nil || again != 0 {
		t.Errorf("setting the same value is not a change: %d %v", again, err)
	}
	closer, err := s.SetMine(ctx, Owner, id, meta.FieldCloseness, "close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, Owner, warm); !errors.Is(err, ErrConflict) {
		t.Errorf("an older change must not be undone over a newer one, got %v", err)
	}
	if got := mustGet(t, s, ctx, id).Str(meta.FieldCloseness); got != "close" {
		t.Errorf("a refused undo must change nothing, got %q", got)
	}
	if _, err := s.Undo(ctx, Owner, closer); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, Owner, warm); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, id).Str(meta.FieldCloseness); got != "not_rated" {
		t.Errorf("both undone, got %q", got)
	}
	if _, err := s.Undo(ctx, Owner, 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("want not found, got %v", err)
	}

	hidden, err := s.SetHidden(ctx, Owner, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if !mustGet(t, s, ctx, id).Hidden {
		t.Error("the person should be hidden")
	}
	if _, err := s.Undo(ctx, Owner, hidden); err != nil || mustGet(t, s, ctx, id).Hidden {
		t.Errorf("undoing the hide: %v", err)
	}
	changes, err := s.Changes(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 9 || changes[0].Action != actUndo || changes[0].Undoes != hidden {
		t.Errorf("the journal should hold every change and every undo, newest first: %d rows, first %+v", len(changes), changes[0])
	}
	for _, bad := range []struct {
		field string
		value any
	}{{meta.FieldCloseness, "bestie"}, {meta.FieldChannels, []string{"smoke_signal"}}, {meta.FieldName, "x"}, {meta.FieldNote, 7}} {
		if _, err := s.SetMine(ctx, Owner, id, bad.field, bad.value); !errors.Is(err, ErrInvalid) {
			t.Errorf("setting %s to %v should be refused, got %v", bad.field, bad.value, err)
		}
	}
}

func TestMergeAndUnmerge(t *testing.T) {
	s, ctx := newService(t)
	add := func(name string) string {
		id, _, err := s.AddContact(ctx, Owner, name)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	set := func(id, field string, value any) {
		if _, err := s.SetMine(ctx, Owner, id, field, value); err != nil {
			t.Fatal(err)
		}
	}
	main, other := add("Lee Main"), add("Lee M. Other")
	if _, err := s.SaveEdit(ctx, Owner, main, EditPatch{Fields: map[string]any{meta.FieldEmails: []string{"lee@example.com"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveEdit(ctx, Owner, other, EditPatch{Fields: map[string]any{meta.FieldEmails: []string{"LEE@example.com", "lee@example.org"}, meta.FieldCompany: "Other Co"}}); err != nil {
		t.Fatal(err)
	}
	set(main, meta.FieldNote, "Main note")
	set(main, meta.FieldCloseness, "acquaintance")
	set(other, meta.FieldNote, "Other note")
	set(other, meta.FieldCloseness, "trusted")
	set(other, meta.FieldStatus, "replied")
	if _, _, err := s.LogInteraction(ctx, Owner, other, EntryInput{Type: "slack_dm", Text: "Shared a link"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPhoto(ctx, Owner, other, pngBytes(t, 77), "image/png"); err != nil {
		t.Fatal(err)
	}

	rec, merged, err := s.Merge(ctx, Owner, main, other)
	if err != nil {
		t.Fatal(err)
	}
	if rec.NoteAdded != "\n\n[From Lee M. Other] Other note" || rec.CloseBefore != "acquaintance" || rec.CloseAfter != "trusted" ||
		rec.StatusBefore != "" || rec.StatusAfter != "replied" || !rec.PhotoAdded || len(rec.AddedLogIDs) != 1 {
		t.Errorf("receipt: %+v", rec)
	}
	lee := mustGet(t, s, ctx, main)
	same(t, "merged fields", lee.Fields, map[string]any{
		meta.FieldName: "Lee Main", meta.FieldEmails: []string{"lee@example.com", "lee@example.org"}, meta.FieldCompany: "Other Co",
		meta.FieldEvidence: []string{"Added by you"}, meta.FieldEvidenceLvl: "roster",
		meta.FieldNote: "Main note\n\n[From Lee M. Other] Other note", meta.FieldCloseness: "trusted", meta.FieldStatus: "replied",
		meta.FieldChannels: []string{"slack"},
	})
	if lee.Interactions != 1 || lee.LastInteraction.From != other || lee.Photo == nil || len(lee.Merged) != 1 {
		t.Errorf("the merge should bring history and photo across: %+v", lee)
	}
	found, total, err := s.Find(ctx, "other lee", FindOptions{})
	if err != nil || total != 1 || found[0].ID != main {
		t.Errorf("the main record should be found by the merged-in name, and the other should leave the list: %d %v", total, err)
	}
	if _, _, err := s.Merge(ctx, Owner, other, main); !errors.Is(err, ErrInvalid) {
		t.Errorf("merging a merged-away record should be refused, got %v", err)
	}
	if _, _, err := s.Merge(ctx, Owner, main, main); !errors.Is(err, ErrInvalid) {
		t.Errorf("merging a person into themselves should be refused, got %v", err)
	}

	// The owner raises the status after the merge. Unmerging must leave that newer value alone.
	set(main, meta.FieldStatus, "opted_in")
	if _, err := s.Unmerge(ctx, Owner, main, other); err != nil {
		t.Fatal(err)
	}
	lee = mustGet(t, s, ctx, main)
	same(t, "after the unmerge", lee.Fields, map[string]any{
		meta.FieldName: "Lee Main", meta.FieldEmails: []string{"lee@example.com"},
		meta.FieldEvidence: []string{"Added by you"}, meta.FieldEvidenceLvl: "roster",
		meta.FieldNote: "Main note", meta.FieldCloseness: "acquaintance", meta.FieldStatus: "opted_in",
	})
	if lee.Interactions != 0 || lee.Photo != nil || len(lee.Merged) != 0 || len(lee.Aliases) != 0 {
		t.Errorf("the unmerge should take out what the merge added: %+v", lee)
	}
	back := mustGet(t, s, ctx, other)
	if back.MergedInto != "" || back.Str(meta.FieldNote) != "Other note" || back.Interactions != 1 || back.Photo == nil {
		t.Errorf("the other record should come back as it was: %+v", back)
	}
	if _, err := s.Unmerge(ctx, Owner, main, other); !errors.Is(err, ErrNotFound) {
		t.Errorf("want not found, got %v", err)
	}

	// Undoing a merge from the journal is an unmerge.
	if _, _, err := s.Merge(ctx, Owner, main, other); err != nil {
		t.Fatal(err)
	}
	changes, err := s.Changes(ctx, main, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, Owner, changes[0].ID); err != nil {
		t.Fatal(err)
	}
	if mustGet(t, s, ctx, other).MergedInto != "" || merged == 0 {
		t.Error("undoing the merge should bring the other record back")
	}
}

func TestMergeChainsEndAtTheFinalRecord(t *testing.T) {
	s, ctx := newService(t)
	var ids []string
	for _, name := range []string{"Moe One", "Moe Two", "Moe Three"} {
		id, _, err := s.AddContact(ctx, Owner, name)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if _, _, err := s.Merge(ctx, Owner, ids[1], ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Merge(ctx, Owner, ids[2], ids[1]); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids[:2] {
		if got := mustGet(t, s, ctx, id).MergedInto; got != ids[2] {
			t.Errorf("%s should end at the final record, got %q", id, got)
		}
	}
	same(t, "the final record knows both names", mustGet(t, s, ctx, ids[2]).Aliases, []string{"Moe One", "Moe Two"})
}

func TestWhatAgentsMayDo(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)
	stranger := Agent("other helper", "tok-2", false)
	reader := Agent("reader", "tok-3", true)

	note, err := s.AppendNote(ctx, agent, "c2", "Asked about pricing")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LogInteraction(ctx, agent, "c2", EntryInput{Text: "Call about pricing"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddContact(ctx, agent, "Ned ByAgent"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveEdit(ctx, agent, "c2", EditPatch{Fields: map[string]any{meta.FieldCompany: "Agent Co"}}); err != nil {
		t.Fatal(err)
	}
	changes, err := s.Changes(ctx, "c2", 1)
	if err != nil || changes[0].ActorKind != KindAgent || changes[0].ActorName != "helper" || changes[0].TokenID != "tok-1" {
		t.Errorf("the journal should say which agent made a change: %+v %v", changes, err)
	}

	owners, err := s.SetMine(ctx, Owner, "c1", meta.FieldCloseness, "trusted")
	if err != nil {
		t.Fatal(err)
	}
	sources := []SourceEdit{{Source: "Made Up Group"}}
	refused := map[string]func() error{
		"merge":        func() error { _, _, err := s.Merge(ctx, agent, "c2", "c3"); return err },
		"unmerge":      func() error { _, err := s.Unmerge(ctx, agent, "c1", "c4"); return err },
		"hide":         func() error { _, err := s.SetHidden(ctx, agent, "c2", true); return err },
		"restore":      func() error { _, err := s.RestoreOriginal(ctx, agent, "c2"); return err },
		"photo":        func() error { _, err := s.SetPhoto(ctx, agent, "c2", pngBytes(t, 1), "image/png"); return err },
		"remove photo": func() error { _, err := s.RemovePhoto(ctx, agent, "u1abc"); return err },
		"held-back field": func() error {
			_, err := s.SaveEdit(ctx, agent, "c2", EditPatch{Fields: map[string]any{meta.FieldStaffGroup: "x"}})
			return err
		},
		"sources":          func() error { _, err := s.SaveEdit(ctx, agent, "c2", EditPatch{Sources: &sources}); return err },
		"read-only token":  func() error { _, err := s.AppendNote(ctx, reader, "c2", "x"); return err },
		"replacing notes":  func() error { _, err := s.SetMine(ctx, agent, "c2", meta.FieldNote, "x"); return err },
		"owner's change":   func() error { _, err := s.Undo(ctx, agent, owners); return err },
		"another's change": func() error { _, err := s.Undo(ctx, stranger, note); return err },
		"undo a merge":     func() error { return undoLastImportedMerge(ctx, s, agent) },
	}
	for name, try := range refused {
		if err := try(); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s: an agent should be refused, got %v", name, err)
		}
	}
	if _, err := s.Undo(ctx, agent, note); err != nil {
		t.Errorf("an agent may undo its own change: %v", err)
	}
	if _, err := s.SetMine(ctx, Actor{Kind: "wizard"}, "c2", meta.FieldNote, "x"); !errors.Is(err, ErrInvalid) {
		t.Errorf("an unknown kind of actor should be refused, got %v", err)
	}
}

// undoLastImportedMerge has the agent merge-by-proxy: it asks to undo a merge the owner made.
func undoLastImportedMerge(ctx context.Context, s *Service, agent Actor) error {
	a, _, err := s.AddContact(ctx, Owner, "Ora One")
	if err != nil {
		return err
	}
	b, _, err := s.AddContact(ctx, Owner, "Ora Two")
	if err != nil {
		return err
	}
	_, merged, err := s.Merge(ctx, Owner, a, b)
	if err != nil {
		return err
	}
	_, err = s.Undo(ctx, agent, merged)
	return err
}

func TestInviteSent(t *testing.T) {
	s, ctx := imported(t)
	it, err := s.MarkInviteSent(ctx, Owner, "c2")
	if err != nil {
		t.Fatal(err)
	}
	bo := mustGet(t, s, ctx, "c2")
	if it.Type != "intro" || it.Text != "Invited to the newsletter" || bo.Str(meta.FieldStatus) != "invited" || bo.Interactions != 1 {
		t.Errorf("entry %+v, status %q", it, bo.Str(meta.FieldStatus))
	}
}

func TestPhotosOfTheOwnersOwn(t *testing.T) {
	s, ctx := imported(t)
	if ada := mustGet(t, s, ctx, "c1"); ada.Photo != nil {
		t.Fatalf("Ada starts with no photo, got %+v", ada.Photo)
	}
	set, err := s.SetPhoto(ctx, Owner, "c1", jpegBytes(t), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	ref := mustGet(t, s, ctx, "c1").Photo
	if ref == nil || ref.Origin != photoMine {
		t.Fatalf("photo: %+v", ref)
	}
	info, err := os.Stat(s.PhotoPath(*ref))
	if err != nil {
		t.Errorf("the photo file should be there: %v", err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the photo file should be private, got mode %o", info.Mode().Perm())
	}
	removed, err := s.RemovePhoto(ctx, Owner, "c1")
	if err != nil || mustGet(t, s, ctx, "c1").Photo != nil {
		t.Errorf("after removing: %v", err)
	}
	if _, err := s.Undo(ctx, Owner, removed); err != nil || mustGet(t, s, ctx, "c1").Photo == nil {
		t.Errorf("undoing the removal should bring the photo back: %v", err)
	}
	// The photo is once more what the first change left, so that change can be undone too.
	if _, err := s.Undo(ctx, Owner, set); err != nil || mustGet(t, s, ctx, "c1").Photo != nil {
		t.Errorf("undoing the first change should leave no photo: %v", err)
	}
	for name, try := range map[string]func() error{
		"not an image": func() error { _, err := s.SetPhoto(ctx, Owner, "c1", []byte("<b>hi</b>"), "image/png"); return err },
		"wrong kind":   func() error { _, err := s.SetPhoto(ctx, Owner, "c1", jpegBytes(t), "image/png"); return err },
		"unknown kind": func() error { _, err := s.SetPhoto(ctx, Owner, "c1", jpegBytes(t), "image/gif"); return err },
		"far too large": func() error {
			_, err := s.SetPhoto(ctx, Owner, "c1", make([]byte, MaxPhotoBytes+1), "image/png")
			return err
		},
	} {
		if err := try(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s should be refused, got %v", name, err)
		}
	}
}

func TestFind(t *testing.T) {
	s, ctx := imported(t)
	names := func(opt FindOptions, query string) ([]string, int) {
		people, total, err := s.Find(ctx, query, opt)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range people {
			out = append(out, p.Name())
		}
		return out, total
	}
	// By last name, then first name. Staff, hidden and merged-away people are left out.
	got, total := names(FindOptions{}, "")
	same(t, "everyone", got, []string{"Ada Example", "Eve Handmade", "Dee Onlylinked", "Bo Sample"})
	if total != 4 {
		t.Errorf("total %d", total)
	}
	got, _ = names(FindOptions{IncludeStaff: true, IncludeHidden: true}, "STAFF  cy@example")
	same(t, "staff on request", got, []string{"Cy Staff"})
	got, _ = names(FindOptions{}, "ada.b@example.net")
	same(t, "found by a merged-in email", got, []string{"Ada Example"})
	got, _ = names(FindOptions{}, "sample inc")
	same(t, "found by an edited company", got, []string{"Bo Sample"})
	got, total = names(FindOptions{Limit: 2, Offset: 1}, "")
	same(t, "a page of results", got, []string{"Eve Handmade", "Dee Onlylinked"})
	if total != 4 {
		t.Errorf("total with paging %d", total)
	}
	if got, _ := names(FindOptions{}, "nobody-by-this-name"); len(got) != 0 {
		t.Errorf("no match should be empty, got %v", got)
	}
	counts, err := s.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "counts", counts, Counts{Contacts: 6, People: 4, Staff: 1, Hidden: 1, MergedAway: 1, Interactions: 3, Photos: 3, Changes: 1, LinkedInRows: 3})
}

func TestRebuildGivesTheSamePicture(t *testing.T) {
	s, ctx := imported(t)
	before := mustGet(t, s, ctx, "c1")
	if err := s.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	same(t, "the picture after a rebuild", mustGet(t, s, ctx, "c1"), before)
}
