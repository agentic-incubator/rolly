// Package enrich fills gaps with Hunter.io (ADR-008): who can be looked up, what it may cost, and
// the run itself. It reads and changes the rolodex only through internal/core.
package enrich

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// Fields are what may be asked for, in the order the screen shows them.
var Fields = []string{meta.FieldRole, meta.FieldEmails, meta.FieldCompany, meta.FieldLocation, meta.FieldPhones}

// The most each lookup can cost, in Hunter's credits.
const (
	costEnrich = 0.2
	costFind   = 1.0
)

// Hints help with one person who has nothing else to match on.
type Hints struct {
	Company string `json:"company,omitempty"`
	Domain  string `json:"domain,omitempty"`
}

// job is how one person would be looked up.
type job struct {
	email, linkedin, name, company, domain string
	missing                                []string // what was asked for and is empty
}

func (j job) wantsEmail() bool { return slices.Contains(j.missing, meta.FieldEmails) }

// byEnrich says whether the cheaper lookup can be asked, byFind whether an email can be searched for.
func (j job) byEnrich() bool { return j.email != "" || j.linkedin != "" }
func (j job) byFind() bool {
	return j.wantsEmail() && (j.linkedin != "" || j.name != "" && (j.company != "" || j.domain != ""))
}

func (j job) most() float64 {
	var out float64
	if j.byEnrich() {
		out += costEnrich
	}
	if j.byFind() {
		out += costFind
	}
	return out
}

// Why people are left out, in words.
const (
	whyHidden  = "hidden by you"
	whyStaff   = "community staff"
	whyStatus  = "marked as not to be looked up"
	whyBlocked = "asked Hunter not to use their data"
	whyRecent  = "asked about recently"
	whyFull    = "nothing you ticked is missing"
	whyNoMatch = "no email, LinkedIn link or company to match on"
)

type rules struct {
	m      *meta.Meta
	memory map[string]core.Asked
	since  string // asked on or after this date is too recent; "" means ask again
}

func (s *Service) rules(ctx context.Context, again bool) (rules, error) {
	m, err := s.Core.Meta(ctx)
	if err != nil {
		return rules{}, err
	}
	memory, err := s.Core.LookupMemory(ctx)
	if err != nil {
		return rules{}, err
	}
	r := rules{m: m, memory: memory}
	if days := number(m, meta.SettingHunterMissDays); days > 0 && !again {
		r.since = s.now().AddDate(0, 0, -days+1).Format(time.DateOnly)
	}
	return r, nil
}

// family is a person and everyone merged into them: what any of those records refuses still holds.
func (s *Service) family(ctx context.Context, c *core.Contact) ([]*core.Contact, error) {
	ids, err := s.Core.Family(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	out := []*core.Contact{c}
	for _, id := range ids[1:] {
		card, err := s.Core.Card(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, card.Contact)
	}
	return out, nil
}

// plan decides how to look one person up, or says why not. family is c and everyone merged into them.
func (r rules) plan(family []*core.Contact, want []string, hints Hints) (job, string) {
	c := family[0]
	var noLookup, blocked, hidden bool
	for _, member := range family {
		noLookup = noLookup || r.noLookup(member)
		hidden = hidden || member.Hidden
		blocked = blocked || r.memory[member.ID].Outcome == core.ItemBlocked
	}
	switch asked := r.memory[c.ID]; {
	case hidden || c.MergedInto != "":
		return job{}, whyHidden
	case c.Staff:
		return job{}, whyStaff
	case noLookup:
		return job{}, whyStatus
	case blocked:
		return job{}, whyBlocked
	case r.since != "" && asked.Date >= r.since:
		return job{}, whyRecent
	}
	j := job{linkedin: handle(c.List(meta.FieldLinks)), name: c.Name(), company: c.Str(meta.FieldCompany), domain: domain(hints.Domain)}
	if hints.Company != "" {
		j.company = strings.TrimSpace(hints.Company)
	}
	if emails := c.List(meta.FieldEmails); len(emails) > 0 {
		j.email = emails[0]
	}
	for _, key := range want {
		if c.Str(key) == "" && len(c.List(key)) == 0 {
			j.missing = append(j.missing, key)
		}
	}
	switch {
	case len(j.missing) == 0:
		return j, whyFull
	case !j.byEnrich() && !j.byFind():
		return j, whyNoMatch
	}
	return j, ""
}

func (r rules) noLookup(c *core.Contact) bool {
	o, ok := r.m.Option(meta.VocabStatus, c.Str(meta.FieldStatus))
	return ok && o.Flag(meta.FlagNoLookup)
}

// handle is the name part of a person's LinkedIn profile address.
func handle(links []string) string {
	for _, link := range links {
		if !strings.Contains(link, "://") {
			link = "https://" + link
		}
		u, err := url.Parse(link)
		if err != nil || u.Hostname() != "linkedin.com" && !strings.HasSuffix(u.Hostname(), ".linkedin.com") {
			continue
		}
		if rest, ok := strings.CutPrefix(u.Path, "/in/"); ok {
			if name, _, _ := strings.Cut(rest, "/"); name != "" {
				return name
			}
		}
	}
	return ""
}

// domain reduces what was typed to a bare web domain.
func domain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if _, after, ok := strings.Cut(s, "://"); ok {
		s = after
	}
	s, _, _ = strings.Cut(strings.TrimPrefix(s, "@"), "/")
	if !strings.Contains(s, ".") || strings.ContainsAny(s, " ?#@") {
		return ""
	}
	return s
}

// sameName says whether Hunter is talking about the same person (the owner's rule, 2026-12-22):
// the surname is the same, and the first name is the same, a short form of it (Matt, Matthew) or a
// common nickname (Bill, William). Anything else waits for the owner.
func sameName(ours, theirs string) bool {
	words := func(s string) []string {
		out := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' })
		return slices.DeleteFunc(out, func(w string) bool { return slices.Contains(titles, w) })
	}
	a, b := words(ours), words(theirs)
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	surname := b[len(b)-1]
	at := slices.Index(a, surname)
	if at < 1 {
		return false
	}
	return slices.ContainsFunc(a[:at], func(first string) bool { return sameFirstName(first, b[0]) })
}

var titles = []string{"dr", "mr", "mrs", "ms", "mx", "prof", "sir"}

func sameFirstName(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	// A short form is the start of the long one. Under three letters says too little.
	if a == b || len([]rune(a)) >= 3 && strings.HasPrefix(b, a) {
		return true
	}
	return slices.ContainsFunc(nicknames, func(group string) bool {
		names := strings.Fields(group)
		return slices.Contains(names, a) && slices.Contains(names, b)
	})
}

// nicknames are common English ones that are not simply the start of the long name. Each line is one
// family of names.
var nicknames = []string{
	"william bill billy will willy liam", "robert bob bobby rob robbie", "richard dick rick ricky rich",
	"elizabeth liz lizzie beth betty eliza libby", "margaret maggie meg peggy peg", "james jim jimmy jamie",
	"john jack johnny jon", "edward ed eddie ted teddy ned", "anthony tony", "michael mike mick mickey",
	"katherine catherine kathryn kate katie kathy cathy kit", "charles charlie chuck chas",
	"henry harry hank", "joseph joe joey", "andrew andy drew", "nicholas nick nicky",
	"alexander alexandra alex sandy xander lex", "susan sue suzie susie", "patricia pat patty trish tricia",
	"patrick pat paddy", "deborah debra deb debbie", "barbara barb babs", "jennifer jen jenny",
	"rebecca becky becca", "christopher christina christine chris kit", "stephen steven steve",
	"anthea thea", "theodore theo ted", "francis frank frankie fran", "frances fran frannie",
	"victoria vicky tori", "virginia ginny", "dorothy dot dottie", "lawrence laurence larry",
	"ronald ron ronnie", "gregory greg", "jeffrey geoffrey jeff geoff", "samuel samantha sam sammy",
	"benjamin ben benji", "daniel danielle dan danny dani", "matthew matt matty", "zachary zack zach",
}

// Skip is how many people were left out for one reason.
type Skip struct {
	Why   string `json:"why"`
	Count int    `json:"count"`
}

// Preview is what a run would do. Nothing has been sent.
type Preview struct {
	Chosen     int      `json:"chosen"`
	Ready      int      `json:"ready"`
	Skipped    []Skip   `json:"skipped"`
	Most       float64  `json:"most"`        // the most credits it could use
	Fits       int      `json:"fits"`        // how many people the run's limit covers
	Limit      float64  `json:"limit"`       // the most one run may use
	NeedsMatch bool     `json:"needs_match"` // one person, and nothing to match on
	People     []string `json:"-"`
}
