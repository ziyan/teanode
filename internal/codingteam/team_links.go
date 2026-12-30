package codingteam

import (
	"net/url"
	"regexp"
	"strings"
)

// Numbers of pull requests, merge requests and tickets in what a session says,
// as links: "#12" says nothing on a phone, and the session never links it.

var (
	// numberLinkSkipped is what a number inside is left alone: code, a link
	// that is there already, and a plain address.
	numberLinkSkipped = regexp.MustCompile("(?s)```.*?(?:```|$)|`[^`\n]*`|!?\\[[^\\]\n]*\\]\\([^)\n]*\\)|<?https?://[^\\s)>]+")
	numberLinkPattern = regexp.MustCompile(`(^|[\s(\["'“,;:/])((?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+)?([#!])([1-9]\d{0,6})\b`)
)

// LinkNumbers makes the numbers in Markdown links into the repository at
// repositoryUrl, or into the one named before the number on the same service.
// Without a repository the text stays as it is.
func LinkNumbers(text, repositoryUrl string) string {
	page, err := url.Parse(repositoryUrl)
	if err != nil || page.Host == "" || !strings.ContainsAny(text, "#!") {
		return text
	}
	isGitHub := page.Host == "github.com"
	service := page.Scheme + "://" + page.Host + "/"
	link := func(plain string) string {
		return numberLinkPattern.ReplaceAllStringFunc(plain, func(found string) string {
			parts := numberLinkPattern.FindStringSubmatch(found)
			before, repository, mark, number := parts[1], parts[2], parts[3], parts[4]
			address := strings.TrimSuffix(repositoryUrl, "/")
			if repository != "" {
				address = service + repository
			}
			switch {
			case isGitHub && mark == "#":
				// GitHub sends a pull request's number on to its page.
				address += "/issues/" + number
			case !isGitHub && mark == "#":
				address += "/-/issues/" + number
			case !isGitHub && mark == "!":
				address += "/-/merge_requests/" + number
			default:
				return found
			}
			return before + "[" + repository + mark + number + "](" + address + ")"
		})
	}
	var linked strings.Builder
	position := 0
	for _, skipped := range numberLinkSkipped.FindAllStringIndex(text, -1) {
		linked.WriteString(link(text[position:skipped[0]]))
		linked.WriteString(text[skipped[0]:skipped[1]])
		position = skipped[1]
	}
	linked.WriteString(link(text[position:]))
	return linked.String()
}
