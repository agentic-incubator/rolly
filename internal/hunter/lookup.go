package hunter

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"unicode"
)

// The two lookups rolly uses. Each sends only what finds the person, and reads only the few facts
// rolly has a place for. Everything Hunter answers is other people's text: it is cut short here and
// kept as data.

// Query says who to look up. Send as little as finds them.
type Query struct {
	Email    string // Enrich only
	LinkedIn string // the part of a profile address after linkedin.com/in/
	Name     string // Find, with a company or domain
	Company  string
	Domain   string
}

// Answer is what came back.
type Answer struct {
	Name     string // Hunter's name for them, to check against rolly's
	Email    string
	Role     string
	Company  string
	Location string
	Phone    string
	Score    int  // Find only
	Verified bool // Find only: Hunter marks the email valid
	Guess    bool // Find only: not seen on any public page
	Credits  float64
}

// Enrich asks what Hunter knows about an email address or a LinkedIn profile.
func (c *Client) Enrich(ctx context.Context, q Query) (Answer, error) {
	v := url.Values{}
	if q.LinkedIn != "" {
		v.Set("linkedin_handle", q.LinkedIn)
	} else {
		v.Set("email", q.Email)
	}
	var out struct {
		Data struct {
			Name struct {
				Full string `json:"fullName"`
			} `json:"name"`
			Email      string `json:"email"`
			Location   string `json:"location"`
			Phone      string `json:"phone"`
			Employment struct {
				Name  string `json:"name"`
				Title string `json:"title"`
			} `json:"employment"`
		} `json:"data"`
	}
	credits, err := c.get(ctx, "/people/find?"+v.Encode(), &out)
	d := out.Data
	return Answer{Name: fact(d.Name.Full), Email: fact(d.Email), Role: fact(d.Employment.Title),
		Company: fact(d.Employment.Name), Location: fact(d.Location), Phone: fact(d.Phone), Credits: credits}, err
}

// Find asks for a person's work email.
func (c *Client) Find(ctx context.Context, q Query) (Answer, error) {
	v := url.Values{}
	set := func(k, s string) {
		if s != "" {
			v.Set(k, s)
		}
	}
	set("linkedin_handle", q.LinkedIn)
	set("full_name", q.Name)
	set("domain", q.Domain)
	if q.Domain == "" {
		set("company", q.Company)
	}
	var out struct {
		Data struct {
			First        string `json:"first_name"`
			Last         string `json:"last_name"`
			Email        string `json:"email"`
			Position     string `json:"position"`
			Company      string `json:"company"`
			Phone        string `json:"phone_number"`
			Score        int    `json:"score"`
			Verification struct {
				Status string `json:"status"`
			} `json:"verification"`
			Sources []struct{} `json:"sources"`
		} `json:"data"`
	}
	credits, err := c.get(ctx, "/email-finder?"+v.Encode(), &out)
	d := out.Data
	return Answer{Name: fact(strings.TrimSpace(d.First + " " + d.Last)), Email: fact(d.Email), Role: fact(d.Position),
		Company: fact(d.Company), Phone: fact(d.Phone), Score: d.Score,
		Verified: d.Verification.Status == "valid", Guess: len(d.Sources) == 0, Credits: credits}, err
}

// fact is one value from Hunter, on one line and never long.
func fact(s string) string {
	// Control and hidden format characters are dropped: they could rewrite what a terminal shows. The
	// two joiners stay, because some names are spelled with them.
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != '\u200c' && r != '\u200d' {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

// errorID reads Hunter's own short name for what went wrong. Only it is read, never the words.
func errorID(body io.Reader) string {
	var out struct {
		Errors []struct {
			ID string `json:"id"`
		} `json:"errors"`
	}
	if json.NewDecoder(io.LimitReader(body, 4096)).Decode(&out) != nil || len(out.Errors) == 0 {
		return ""
	}
	return out.Errors[0].ID
}
