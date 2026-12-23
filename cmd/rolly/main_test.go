package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/datadir"
	"github.com/agentic-incubator/rolly/internal/store"
)

// Everyone in these tests is made up, and nothing here touches the real home folder: the settings
// file, the data folder and the folder rolly is "run from" are all temporary.

type world struct {
	t    *testing.T
	env  datadir.Env
	home string
	cwd  string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	home, cwd := t.TempDir(), t.TempDir()
	vars := map[string]string{"ROLLY_CONFIG": filepath.Join(home, "config", "rolly.toml")}
	return &world{t: t, home: home, cwd: cwd, env: datadir.Env{Getenv: func(k string) string { return vars[k] }, Home: home, Cwd: cwd}}
}

// rolly runs one command and returns what it printed and its exit code.
func (w *world) rolly(args ...string) (stdout, stderr string, code int) {
	w.t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut, w.env)
	return out.String(), errOut.String(), code
}

// ok runs a command that must succeed.
func (w *world) ok(args ...string) string {
	w.t.Helper()
	out, errOut, code := w.rolly(args...)
	if code != exitOK {
		w.t.Fatalf("rolly %s: exit %d\n%s%s", strings.Join(args, " "), code, out, errOut)
	}
	return out
}

func (w *world) write(rel, body string) string {
	w.t.Helper()
	path := filepath.Join(w.cwd, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return path
}

func wantAll(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("missing %q in:\n%s", p, text)
		}
	}
}

func tinyPhoto(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

const pageContacts = `[
 {"id":"c1","n":"Ada Example","e":["ada@example.com"],"c":"Example Co","k":["https://www.linkedin.com/in/ada-example/"],"w":1,"p":[["Course One","Spring",["forum"],2,"2026-01-10"]]},
 {"id":"c2","n":"Bo Sample","e":[],"r":"Engineer","w":3,"p":[["Course Two",null,["roster"],0,null]]}
]`

const pageMarks = `{"c1":{"close":"Warm","note":"Likes tea","log":[{"id":"l1","date":"2026-03-01","type":"Call","text":"Caught up","at":1770000000000}]},
 "zz9":{"note":"about nobody"}}`

const connectionsCSV = "First Name,Last Name,URL,Email Address,Company,Position,Connected On\n" +
	"Ada,Example,https://www.linkedin.com/in/ada-example,,LinkedIn Co,Chief Example,04 Mar 2025\n" +
	"Dee,Onlylinked,https://www.linkedin.com/in/dee-onlylinked,,Solo LLC,Owner,02 Nov 2024\n"

func TestFromAnEmptyFolderToABackup(t *testing.T) {
	w := newWorld(t)
	data := w.env.DefaultDataDir()

	out := w.ok("init")
	wantAll(t, out, "Made an empty rolodex in "+data, "Wrote the folder's full path", "not inside a git repository")
	if c, had, err := datadir.ReadConfig(w.env.ConfigPath()); err != nil || !had || c.DataDir != data {
		t.Fatalf("the settings file should hold the full path: %+v %v %v", c, had, err)
	}
	wantAll(t, w.ok("init"), "already a rolodex", "left as it is")
	wantAll(t, w.ok("doctor"), "Data folder: "+data, "version 8", "wal mode", "are consistent", "0 people in the list", "All good.")

	w.write("page/contacts.json", pageContacts)
	w.write("page/marks.json", pageMarks)
	out = w.ok("import", "page", "page")
	wantAll(t, out, "Saved a backup first", "Contacts: 2 in the file. 2 new", "brought in for 1 person (1 history entry",
		"could not be placed, because no contact has that id: zz9", `New in the list "Sources": Course One, Course Two`,
		"The folder has no linkedin.json", "A copy of what was read is in "+filepath.Join(data, "imports"))

	out = w.ok("import", "linkedin", w.write("Connections.csv", connectionsCSV))
	wantAll(t, out, "2 connections in all (2 new, 0 already here). 1 are people in your contact list; 1 are known only from LinkedIn")
	photos, _ := json.Marshal([][]string{{"dee-onlylinked", tinyPhoto(t)}, {"c2", "not a picture"}})
	wantAll(t, w.ok("import", "photos", w.write("photos-thumbs.json", string(photos))), "Photos: 1 stored, 1 skipped")

	// Importing the page's data again keeps the marks that are already here.
	wantAll(t, w.ok("import", "page", "page", "--marks", "first"), "0 new, 2 already here", "1 person already had your marks")

	out = w.ok("find", "example")
	wantAll(t, out, "c1", "Ada Example · ada@example.com · Chief Example · Example Co · Course One + LinkedIn", "1 match.")
	if strings.Contains(out, "Bo Sample") {
		t.Errorf("find should narrow to the words given:\n%s", out)
	}
	var found struct {
		Total  int `json:"total"`
		People []struct {
			ID     string         `json:"id"`
			Fields map[string]any `json:"fields"`
		} `json:"people"`
	}
	if err := json.Unmarshal([]byte(w.ok("find", "--json", "--limit", "2")), &found); err != nil {
		t.Fatal(err)
	}
	if found.Total != 3 || len(found.People) != 2 || found.People[0].Fields["closeness"] != "warm" {
		t.Errorf("find --json: %+v", found)
	}
	wantAll(t, w.ok("find", "nobody-by-this-name"), "No one matches.")
	card := w.ok("show", "c1")
	wantAll(t, card, "Ada Example  (c1)", "ada@example.com", "How close you are:     Warm", "Source:                Course One · Spring · seen in forum · 2 posts · last seen 2026-01-10",
		"Source:                LinkedIn connections · connected 2025-03-04", "History", "2026-03-01  Call           Caught up")
	var shown struct {
		Person  struct{ ID string } `json:"person"`
		History []struct {
			Text string `json:"text"`
		} `json:"history"`
	}
	if err := json.Unmarshal([]byte(w.ok("show", "--json", "c1")), &shown); err != nil || shown.Person.ID != "c1" || len(shown.History) != 1 || shown.History[0].Text != "Caught up" {
		t.Errorf("show --json: %+v %v", shown, err)
	}
	if _, errOut, code := w.rolly("show", "zz9"); code != exitFailure || !strings.Contains(errOut, "there is no contact") {
		t.Errorf("show for an unknown id: exit %d %s", code, errOut)
	}
	page2 := w.ok("find", "--limit", "2", "--offset", "2")
	wantAll(t, page2, "Bo Sample", "Showing 1 of 3, starting after the first 2")

	// The owner names a source's short label, marks it core, and fills in a setting.
	wantAll(t, w.ok("meta", "source", "Course One", "--short", "C1", "--core", "yes"), `Course One is now shown as "C1" and is a core source.`)
	wantAll(t, w.ok("meta", "source", "course_two", "--core", "no"), `Course Two is now shown as "Course Two" and is not a core source.`)
	wantAll(t, w.ok("find", "example"), "Example Co · C1 + LinkedIn")
	wantAll(t, w.ok("meta", "set", "owner_name", "Pat Placeholder"), `The setting owner_name is now "Pat Placeholder".`)
	if _, errOut, code := w.rolly("meta", "set", "favourite_colour", "green"); code != exitFailure || !strings.Contains(errOut, "The settings are: ") || !strings.Contains(errOut, "owner_name") {
		t.Errorf("an unknown setting should list the real ones: exit %d %s", code, errOut)
	}
	if _, errOut, code := w.rolly("meta", "source", "Course Ninety", "--core", "yes"); code != exitFailure || errOut == "" {
		t.Errorf("an unknown source should fail: exit %d %s", code, errOut)
	}
	wantAll(t, w.ok("meta", "show"), "How close you are (closeness)", "not_rated", "[default, unrated]", "course_one", "[core]", "Possible duplicates", "agents: write")
	wantAll(t, w.ok("doctor"), "3 people in the list", "1 history entry, 1 photo, 2 LinkedIn connections", "Last import: page")

	elsewhere := t.TempDir()
	wantAll(t, w.ok("backup", "--to", elsewhere), "Saved a backup to "+elsewhere, "the database and 1 photo", "Keep it private")
	zips, _ := filepath.Glob(filepath.Join(elsewhere, "rolly-backup-*.zip"))
	if len(zips) != 1 {
		t.Fatalf("want one backup file, got %v", zips)
	}
	if info, _ := os.Stat(zips[0]); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("a backup should be private, got mode %o", info.Mode().Perm())
	}
	zr, err := zip.OpenReader(zips[0])
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if len(names) != 2 || names[0] != store.FileName || !strings.HasPrefix(names[1], "photos/") {
		t.Errorf("the backup should hold the database and the photo: %v", names)
	}
	if left, _ := filepath.Glob(filepath.Join(elsewhere, ".snapshot-*")); len(left) != 0 {
		t.Errorf("the working copy of the database should be cleared away: %v", left)
	}
	// Four imports, four backups made first.
	if made, _ := filepath.Glob(filepath.Join(data, "backups", "rolly-backup-*.zip")); len(made) != 4 {
		t.Errorf("each import should save a backup first, got %d", len(made))
	}
	// The data folder can be used from anywhere, by its full path or by the settings file.
	w.env.Cwd = t.TempDir()
	wantAll(t, w.ok("find", "ada"), "Ada Example")
	wantAll(t, w.ok("--data-dir", data, "find", "ada"), "Ada Example")
	wantAll(t, w.ok("find", "ada", "--data-dir", data), "Ada Example")

	// A second rolodex somewhere else, chosen at init. The settings file follows it, and says so.
	other := filepath.Join(t.TempDir(), "deep", "rolodex")
	wantAll(t, w.ok("init", "--data-dir", other), "Made an empty rolodex in "+other, "pointed at "+data, "now points at "+other)
	wantAll(t, w.ok("find", "ada"), "No one matches.")
	wantAll(t, w.ok("--data-dir", data, "doctor"), "from the --data-dir flag", "3 people in the list")
}

// A backup is only worth having if it can be put back: unzip it into an empty folder, run init on
// that folder, and everything works again.
func TestABackupCanBePutBack(t *testing.T) {
	w := newWorld(t)
	w.ok("init")
	w.write("page/contacts.json", pageContacts)
	w.write("page/marks.json", pageMarks)
	w.ok("import", "page", "page")
	photos, _ := json.Marshal([][]string{{"c2", tinyPhoto(t)}})
	w.ok("import", "photos", w.write("photos-thumbs.json", string(photos)))
	away := t.TempDir()
	w.ok("backup", "--to", away)
	zips, _ := filepath.Glob(filepath.Join(away, "rolly-backup-*.zip"))
	if len(zips) != 1 {
		t.Fatalf("want one backup, got %v", zips)
	}

	// The computer is lost. Unzip the backup into an empty folder somewhere new.
	restored := filepath.Join(t.TempDir(), "rolodex")
	zr, err := zip.OpenReader(zips[0])
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		dest := filepath.Join(restored, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			t.Fatal(err)
		}
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(in)
		_ = in.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	w.home, w.cwd = t.TempDir(), t.TempDir()
	vars := map[string]string{"ROLLY_CONFIG": filepath.Join(w.home, "rolly.toml")}
	w.env = datadir.Env{Getenv: func(k string) string { return vars[k] }, Home: w.home, Cwd: w.cwd}

	// Before init, rolly says exactly what to run.
	out, _, code := w.rolly("--data-dir", restored, "doctor")
	if code != exitFailure {
		t.Errorf("doctor on a freshly unzipped backup should ask for init, got exit %d", code)
	}
	wantAll(t, out, "rolly init --data-dir "+restored)

	wantAll(t, w.ok("init", "--data-dir", restored), "already a rolodex in "+restored, "left as it is", "Wrote the folder's full path")
	wantAll(t, w.ok("doctor"), "All good.", "2 people in the list", "1 history entry, 1 photo")
	wantAll(t, w.ok("find", "ada"), "Ada Example")
	type result struct {
		People []struct {
			Fields map[string]any  `json:"fields"`
			Photo  json.RawMessage `json:"photo"`
		} `json:"people"`
	}
	var bo, ada result
	if err := json.Unmarshal([]byte(w.ok("find", "--json", "bo")), &bo); err != nil {
		t.Fatal(err)
	}
	if len(bo.People) != 1 || string(bo.People[0].Photo) == "null" || len(bo.People[0].Photo) == 0 {
		t.Errorf("Bo's photo should have come back with the backup: %+v", bo)
	}
	if err := json.Unmarshal([]byte(w.ok("find", "--json", "ada")), &ada); err != nil {
		t.Fatal(err)
	}
	if len(ada.People) != 1 || ada.People[0].Fields["closeness"] != "warm" || ada.People[0].Fields["note"] != "Likes tea" {
		t.Errorf("Ada's marks should have come back with the backup: %+v", ada.People)
	}
	// And it is a working rolodex again: imports and backups run.
	wantAll(t, w.ok("import", "linkedin", w.write("Connections.csv", connectionsCSV)), "Saved a backup first", "2 connections in all")
	wantAll(t, w.ok("backup"), "the database and 1 photo")
}

func sqlOn(t *testing.T, dir string, statements ...string) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = db.Write(context.Background(), func(tx *sql.Tx) error {
		for _, s := range statements {
			if _, err := tx.Exec(s); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, dir, query string) (n int) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Reader().QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRestore(t *testing.T) {
	w := newWorld(t)
	w.ok("init")
	w.write("page/contacts.json", pageContacts)
	w.write("page/marks.json", pageMarks)
	w.ok("import", "page", "page")
	// Access that was on when the backup was made, and that the owner may have removed since.
	sqlOn(t, w.env.DefaultDataDir(),
		`INSERT INTO token (id, name, hash, scope, created_at) VALUES ('t1', 'Desk', 'h1', 'write', 1)`,
		`UPDATE setting SET value = '1' WHERE key = 'remote_on'`,
		`UPDATE setting SET value = 'https://rolly.example.com' WHERE key = 'remote_address'`,
		`INSERT INTO remote_grant (id, client_id, name, site, scope, resource, created_at) VALUES ('g1', 'c1', 'Chat', 'example.com', 'read', 'https://rolly.example.com/mcp', 1)`,
		`INSERT INTO remote_token (hash, grant_id, kind, expires_at) VALUES ('h2', 'g1', 'refresh', 9999999999999)`)
	away := t.TempDir()
	w.ok("backup", "--to", away)
	zips, _ := filepath.Glob(filepath.Join(away, "rolly-backup-*.zip"))
	if len(zips) != 1 {
		t.Fatalf("want one backup, got %v", zips)
	}

	// None of that access comes back.
	out := w.ok("restore", zips[0], "--collection", "checked")
	wantAll(t, out, "1 agent token was switched off", "The remote door is off")
	dir, _ := w.env.CollectionDir("checked")
	for _, q := range []string{
		`SELECT count(*) FROM token WHERE revoked_at IS NULL`,
		`SELECT count(*) FROM setting WHERE key = 'remote_on' AND value = '1'`,
		`SELECT count(*) FROM remote_grant WHERE ended_at IS NULL`,
		`SELECT count(*) FROM remote_token`,
	} {
		if n := count(t, dir, q); n != 0 {
			t.Errorf("%d left: %s", n, q)
		}
	}

	// Contacts that are there are never overwritten; beside them is fine.
	_, errOut, code := w.rolly("restore", zips[0])
	if code != exitFailure {
		t.Fatalf("restore over a rolodex: exit %d", code)
	}
	wantAll(t, errOut, "never overwrites", "--collection")
	wantAll(t, w.ok("restore", zips[0], "--collection", "copy"), "Restored the backup", "has not changed", "Hunter key")
	wantAll(t, w.ok("doctor", "--collection", "copy"), "All good.", "2 people in the list")

	// The database is lost but the folder remains: restore puts it back where it was.
	db := filepath.Join(w.env.DefaultDataDir(), "rolly.db")
	for _, p := range []string{db, db + "-wal", db + "-shm"} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	wantAll(t, w.ok("restore", zips[0]), "Restored the backup into "+w.env.DefaultDataDir())
	wantAll(t, w.ok("doctor"), "All good.", "2 people in the list")

	// A new computer: nothing is set up, and the backup becomes the default.
	w2 := newWorld(t)
	wantAll(t, w2.ok("restore", zips[0]), w2.env.DefaultDataDir(), "Wrote the folder's full path")
	wantAll(t, w2.ok("find", "ada"), "Ada Example")

	// A file that is no backup leaves nothing behind.
	w3 := newWorld(t)
	_, _, code = w3.rolly("restore", w3.write("notes.zip", "hello"))
	if code != exitFailure || exists(w3.env.Root()) {
		t.Errorf("a bad file: exit %d, folder left: %v", code, exists(w3.env.Root()))
	}
}

// rolly never makes a data folder or a database by mistake, and never quietly opens an empty one.
func TestNothingIsMadeByMistake(t *testing.T) {
	w := newWorld(t)
	for _, args := range [][]string{{"find", "ada"}, {"doctor"}, {"backup"}, {"meta", "show"}, {"import", "linkedin", w.write("c.csv", connectionsCSV)}} {
		out, errOut, code := w.rolly(args...)
		if code != exitFailure {
			t.Errorf("rolly %v with no data folder: exit %d", args, code)
		}
		wantAll(t, out+errOut, "rolly init")
	}
	empty := t.TempDir()
	_, errOut, code := w.rolly("--data-dir", empty, "find", "ada")
	if code != exitFailure || !strings.Contains(errOut, "has no database in it") {
		t.Errorf("an empty data folder: exit %d, %s", code, errOut)
	}
	_, errOut, code = w.rolly("--data-dir", filepath.Join(empty, "nope"), "find", "ada")
	if code != exitFailure || !strings.Contains(errOut, "does not exist") {
		t.Errorf("a missing data folder: exit %d, %s", code, errOut)
	}
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Errorf("nothing should have been made in %s: %v", empty, entries)
	}
	if _, err := os.Stat(w.env.Root()); !os.IsNotExist(err) {
		t.Error("only `rolly init` may make the data folder")
	}

	// A bad import changes nothing, and says why.
	w.ok("init")
	for _, bad := range [][]string{
		{"import", "page", w.cwd},
		{"import", "linkedin", w.write("notes.csv", "name,email\nAda,ada@example.com\n")},
		{"import", "photos", w.write("p.json", `[["ada","nope"]]`)},
	} {
		if _, errOut, code := w.rolly(bad...); code != exitFailure || errOut == "" {
			t.Errorf("rolly %v: exit %d, %q", bad, code, errOut)
		}
	}
	wantAll(t, w.ok("doctor"), "0 people in the list")
}

func TestInitRefusesAFolderGitWouldCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := newWorld(t)
	// Some people keep their home folder in git. ~/.rolly is then inside a repository.
	if out, err := exec.Command("git", "-C", w.home, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	_, errOut, code := w.rolly("init")
	if code != exitFailure {
		t.Fatalf("init in a repository that does not ignore .rolly should fail, got exit %d", code)
	}
	wantAll(t, errOut, "does not ignore it", ".gitignore", "Nothing was set up")
	if _, err := os.Stat(w.env.Root()); !os.IsNotExist(err) {
		t.Error("nothing may be left behind in a folder git would commit")
	}
	if _, had, _ := datadir.ReadConfig(w.env.ConfigPath()); had {
		t.Error("the settings file must not point at a refused folder")
	}
	if err := os.WriteFile(filepath.Join(w.home, ".gitignore"), []byte("/.rolly/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantAll(t, w.ok("init"), "Made an empty rolodex", "git ignores it")
	wantAll(t, w.ok("doctor"), "Git: the data folder is inside a git repository, and git ignores it", "All good.")
}

// init never leaves behind a rolodex that someone may think is the one they are getting.
func TestInitKeepsToTheFolderYouHave(t *testing.T) {
	w := newWorld(t)
	chosen := filepath.Join(t.TempDir(), "rolodex")
	w.ok("init", "--data-dir", chosen)
	wantAll(t, w.ok("init"), "already a rolodex in "+chosen, "left as it is")
	if _, err := os.Stat(w.env.Root()); !os.IsNotExist(err) {
		t.Error("init made a second rolodex")
	}

	// The folder is gone, say on a drive that is not plugged in.
	if err := os.Rename(chosen, chosen+"-away"); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := w.rolly("init")
	if code != exitFailure {
		t.Fatalf("init with the chosen folder missing: exit %d", code)
	}
	wantAll(t, errOut, chosen, "Nothing was set up", "--data-dir")
}

// A rolodex made before rolly had a folder of its own is not silently passed over.
func TestInitSeesAnOlderRolodex(t *testing.T) {
	w := newWorld(t)
	old := filepath.Join(w.cwd, ".rolly")
	w.ok("init", "--data-dir", old)
	if err := os.Remove(w.env.ConfigPath()); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := w.rolly("init")
	if code != exitFailure {
		t.Fatalf("init beside an older rolodex: exit %d", code)
	}
	wantAll(t, errOut, "already a rolodex in "+old, "rolly init --data-dir "+old)
}

// A collection is a rolodex of its own, opened by name, and making one leaves the default alone.
func TestCollections(t *testing.T) {
	w := newWorld(t)
	wantAll(t, w.ok("collections"), "No collections yet")
	w.ok("init")
	wantAll(t, w.ok("init", "--collection", "ces-2027"), "Made an empty rolodex", "--collection ces-2027", "has not changed")
	if c, _, err := datadir.ReadConfig(w.env.ConfigPath()); err != nil || c.DataDir != w.env.DefaultDataDir() {
		t.Fatalf("the default moved: %+v %v", c, err)
	}
	wantAll(t, w.ok("collections"), "ces-2027\n", "contacts   (opens by default)")

	// What goes into one stays out of the other, wherever the flag sits.
	w.ok("--collection", "ces-2027", "import", "linkedin", w.write("Connections.csv", connectionsCSV))
	wantAll(t, w.ok("find", "ada", "--collection", "ces-2027"), "Ada Example")
	wantAll(t, w.ok("find", "ada"), "No one matches.")
	wantAll(t, w.ok("doctor", "--collection", "ces-2027"), "from --collection ces-2027", "2 people in the list")

	// A name nobody made is refused, and nothing is made for it.
	_, errOut, code := w.rolly("find", "ada", "--collection", "typo")
	if code != exitFailure {
		t.Errorf("an unknown collection: exit %d", code)
	}
	wantAll(t, errOut, "there is no collection called typo", "rolly init --collection typo")
	if dir, _ := w.env.CollectionDir("typo"); hasRolodex(dir) {
		t.Error("a mistyped name made a rolodex")
	}
	for _, args := range [][]string{{"init", "--collection", "../x"}, {"find", "a", "--collection", "ces-2027", "--data-dir", w.cwd}, {"demo", "x", "--collection", "ces-2027"}} {
		if _, _, code := w.rolly(args...); code != exitUsage {
			t.Errorf("rolly %v: exit %d, want a usage error", args, code)
		}
	}
}

// What rolly tells you to run next opens the same rolodex.
func TestFollowUpCommandsKeepToTheSameFolder(t *testing.T) {
	a := &app{env: newWorld(t).env}
	found := datadir.Found{Dir: "/x/y"}
	for _, c := range []struct{ collection, dataDir, dir, want string }{
		{"", "", "/x/y", ""},
		{"ces-2027", "", "/x/y", " --collection ces-2027"},
		{"", "y", "/x/y", " --data-dir /x/y"},
		{"", "y z", "/x/y z", ` --data-dir "/x/y z"`},
	} {
		a.collection, a.dataDir, found.Dir = c.collection, c.dataDir, c.dir
		if got := a.where(found); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}

// With a folder of your own as the default, the list says so.
func TestCollectionsWithADefaultElsewhere(t *testing.T) {
	w := newWorld(t)
	mine := filepath.Join(t.TempDir(), "mine")
	w.ok("init", "--data-dir", mine)
	w.ok("init", "--collection", "contacts")
	wantAll(t, w.ok("collections"), "contacts\n", "Without --collection, rolly opens "+mine)
}

func TestDoctorSpeaksUp(t *testing.T) {
	w := newWorld(t)
	w.ok("init")
	if runtime.GOOS == "windows" {
		// A mode cannot open a folder to other people on Windows, so there is nothing to speak up
		// about. doctor must say that it did not check, and must not offer a chmod.
		out := w.ok("doctor")
		wantAll(t, out, "On Windows rolly cannot check who else may open the data folder", "All good.")
		if strings.Contains(out, "chmod") {
			t.Errorf("doctor offered a chmod on Windows:\n%s", out)
		}
		return
	}
	data := w.env.DefaultDataDir()
	if err := os.Chmod(data, 0o755); err != nil { //nolint:gosec // the test makes the folder too open on purpose
		t.Fatal(err)
	}
	out, _, code := w.rolly("doctor")
	if code != exitFailure {
		t.Errorf("doctor should fail when others can open the data folder, got exit %d", code)
	}
	wantAll(t, out, "FAIL", "Other people on this computer can open", "chmod 700", "Nothing was changed")
}

func TestCommandLine(t *testing.T) {
	w := newWorld(t)
	wantAll(t, w.ok("help"), "Commands:", "init", "doctor", "import", "backup", "find", "show", "insights", "licenses")
	wantAll(t, w.ok("help", "import"), "rolly import page <folder>", "rolly import linkedin")
	wantAll(t, w.ok("find", "--help"), "rolly find")
	wantAll(t, w.ok("--version"), "rolly dev (database version 8)")
	wantAll(t, w.ok("licenses"), "under the MIT licence", "MIT License", "Copyright (c) 2026 The rolly authors", "Third-party notices for rolly", "modernc.org/sqlite v", "SIL OPEN FONT LICENSE", "UNICODE LICENSE V3")
	for _, args := range [][]string{{}, {"fly"}, {"--nope"}, {"init", "extra"}, {"import"}, {"import", "fax", "x"}, {"import", "page"}, {"import", "page", "x", "--marks", "sometimes"},
		{"find", "--limit", "0"}, {"find", "--limit", "9999"}, {"find", "--wat"}, {"find", "--offset", "-1"}, {"show"}, {"show", "a", "b"}, {"meta"}, {"meta", "paint"}, {"meta", "source"}, {"meta", "source", "x"},
		{"meta", "source", "x", "--core", "maybe"}, {"meta", "set", "owner_name"}, {"backup", "extra"}, {"doctor", "extra"}, {"version", "extra"}, {"licenses", "extra"}} {
		if _, errOut, code := w.rolly(args...); code != exitUsage || errOut == "" {
			t.Errorf("rolly %v: want a usage error, got exit %d %q", args, code, errOut)
		}
	}
}
