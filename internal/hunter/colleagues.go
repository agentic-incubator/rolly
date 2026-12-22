package hunter

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// Finding people at a company. Only the web domain and the filters are sent.

// Counts is how many people Hunter knows at a domain. It names nobody and costs nothing.
type Counts struct {
	Total       int            `json:"total"`
	Departments map[string]int `json:"departments"`
}

// Count asks Hunter how many people it knows at a domain.
func (c *Client) Count(ctx context.Context, domain string) (Counts, error) {
	var out struct {
		Data struct {
			Total      int            `json:"total"`
			Department map[string]int `json:"department"`
		} `json:"data"`
	}
	_, err := c.get(ctx, "/email-count?"+url.Values{"domain": {domain}, "type": {"personal"}}.Encode(), &out)
	return Counts{Total: out.Data.Total, Departments: out.Data.Department}, err
}

// Search says which people are wanted. Every list may be empty.
type Search struct {
	Domain      string
	Departments []string
	Seniority   []string
	Titles      []string
	Limit       int
}

// Person is one person a search found.
type Person struct {
	First, Last, Email, Role, Phone string
	Score                           int
	Guess                           bool // not seen on any public page
}

// Find people at a company. It returns the company's name as Hunter has it, the people, and the
// credits Hunter says it used.
func (c *Client) Colleagues(ctx context.Context, q Search) (company string, people []Person, credits float64, err error) {
	v := url.Values{"domain": {q.Domain}, "limit": {strconv.Itoa(q.Limit)}, "type": {"personal"}, "required_field": {"full_name"}}
	for key, list := range map[string][]string{"department": q.Departments, "seniority": q.Seniority, "job_titles": q.Titles} {
		if len(list) > 0 {
			v.Set(key, strings.Join(list, ","))
		}
	}
	var out struct {
		Data struct {
			Organization string `json:"organization"`
			Emails       []struct {
				Value      string     `json:"value"`
				Confidence int        `json:"confidence"`
				First      string     `json:"first_name"`
				Last       string     `json:"last_name"`
				Position   string     `json:"position"`
				Phone      string     `json:"phone_number"`
				Sources    []struct{} `json:"sources"`
			} `json:"emails"`
		} `json:"data"`
	}
	credits, err = c.get(ctx, "/domain-search?"+v.Encode(), &out)
	for _, e := range out.Data.Emails {
		if len(people) == q.Limit {
			break
		}
		people = append(people, Person{First: fact(e.First), Last: fact(e.Last), Email: fact(e.Value), Role: fact(e.Position),
			Phone: fact(e.Phone), Score: e.Confidence, Guess: len(e.Sources) == 0})
	}
	return fact(out.Data.Organization), people, credits, err
}
