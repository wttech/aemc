package cloudmanager

import (
	"fmt"

	"github.com/yosida95/uritemplate/v3"
)

// Link is a HAL link; a templated one is expanded with RFC 6570 variables.
type Link struct {
	Href      string `json:"href"`
	Templated bool   `json:"templated"`
}

// Links are the '_links' of a resource, keyed by link relation.
type Links map[string]Link

// Expand resolves a templated link; a plain link is returned as it is.
func (l Link) Expand(vars map[string]string) (string, error) {
	if !l.Templated {
		return l.Href, nil
	}
	template, err := uritemplate.New(l.Href)
	if err != nil {
		return "", fmt.Errorf("cannot parse link template '%s': %w", l.Href, err)
	}
	values := uritemplate.Values{}
	for name, value := range vars {
		values.Set(name, uritemplate.String(value))
	}
	return template.Expand(values)
}

// Paged is implemented by every list resource, so pages are followed through their 'next' link.
// Cloud Manager gives a 'next' link on the last page too, so the total and an empty page end the listing.
type Paged interface {
	nextLink() (Link, bool)
	total() (int, bool)
}

type page struct {
	Links Links `json:"_links"`
	Total *int  `json:"_totalNumberOfItems"`
}

func (p page) total() (int, bool) {
	if p.Total == nil {
		return 0, false
	}
	return *p.Total, true
}

func (p page) nextLink() (Link, bool) {
	link, ok := p.Links["next"]
	return link, ok && link.Href != ""
}
