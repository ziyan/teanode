package models

import (
	"net/url"
	"regexp"
	"strings"
)

// The agent links to the dashboard in schemes of its own rather than in
// addresses, because it does not know the address the person reads it at:
// a message it cites is [subject](mail:ITEM_ID), a page of its memory is
// [name](memory:PATH), and one fact of that page [name](memory:PATH#N). The
// dashboard draws them as links to its own pages.

// mailItemPattern is an item id as a mail: link may carry one.
var mailItemPattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// factNumberPattern is the fact a memory: link may point at.
var factNumberPattern = regexp.MustCompile(`^[0-9]{1,6}$`)

// ownerPattern is the username a memory: link may end with, "@ada", to name
// whose shared page it is. Only the characters that need no escaping in an
// address: a username with others cannot be linked, and is left as its words.
var ownerPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,64}$`)

// DashboardPath is the path in the dashboard a link of its own schemes
// opens, or "" when what follows the scheme is not one it could be. It is
// strict because the text is a model's: a memory: path is only a path the
// graph could hold, so no query, no "..", and nothing else rides along.
//
// A fact's number is accepted and not carried: the Knowledge page opens a
// page, not a place in it.
//
// A page another person shared with the person is cited as
// [name](memory:PATH#N@username), the username last, and opens in the
// Knowledge page's "Shared with you" with ?owner=username. Spoken, the
// citation is "people/a-grandparent#3 (shared by Ada)".
func DashboardPath(scheme, target string) string {
	switch scheme {
	case "mail":
		if !mailItemPattern.MatchString(target) {
			return ""
		}
		// Starred opens any item by id, whichever folder it is in.
		return "/mailbox/starred/" + target
	case "memory":
		target, owner, hasOwner := strings.Cut(target, "@")
		if hasOwner && !ownerPattern.MatchString(owner) {
			return ""
		}
		path, fact, hasFact := strings.Cut(target, "#")
		if hasFact && !factNumberPattern.MatchString(fact) {
			return ""
		}
		if ValidPath(path) != nil {
			return ""
		}
		segments := strings.Split(path, "/")
		for index, segment := range segments {
			segments[index] = url.PathEscape(segment)
		}
		address := "/knowledge/" + strings.Join(segments, "/")
		if hasOwner {
			address += "?owner=" + url.QueryEscape(owner)
		}
		return address
	}
	return ""
}
