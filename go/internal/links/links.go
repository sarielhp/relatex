// Package links is the Go port of Relatex::PaperExternalLinks' catalog and of
// PaperFrontmatter's href checks: the external links hyperref executed, each with a target a
// reader can follow or the reason it cannot.
//
// It is in the model layer (decision 102): it imports only utilities, and the model's link
// graph (extlinks) and the outputs read its href checks and ORCID names.
package links

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/rubyuri"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/stream"
)

var email = regexp.MustCompile(`\A[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\z`)
var unsafeCharacters = regexp.MustCompile(`[\x00-\x20\x7f]`)

// Catalog is PaperExternalLinks.catalog: link id to its definition.
func Catalog(records []map[string]any) map[int64]map[string]any {
	rows := []map[string]any{}
	for _, row := range records {
		if row["kind"] == "external_link" && row["type"] == "definition" {
			rows = append(rows, row)
		}
	}
	if len(rows) > 0 && !stream.Enabled(records[0], "external-links-0.1") {
		stagefail.Fail("External links require their declared extension")
	}
	return Definitions(rows)
}

// Definitions is PaperExternalLinks.definitions. A URL copied with spaces keeps them,
// percent-encoded; spaces around it are dropped, as browsers do. A target no reader can
// follow (no scheme: "notes.pdf") is kept, marked unsupported with the reason.
func Definitions(rows []map[string]any) map[int64]map[string]any {
	result := map[int64]map[string]any{}
	for _, row := range rows {
		link, isInt := row["link"].(int64)
		_, seen := result[link]
		keys := []string{}
		for key := range row {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"href", "kind", "link", "seq", "source", "type"}) || row["source"] != "hyperref-execution" ||
			!isInt || link <= 0 || seen {
			stagefail.Fail("Malformed or duplicate external-link execution")
		}
		copied := map[string]any{}
		maps.Copy(copied, row)
		rawHref, hasHref := row["href"]
		if !hasHref {
			stagefail.LookupFail("href")
		}
		hrefText, isStr := rawHref.(string)
		if !isStr {
			stagefail.Fail("expected a string, got %T", rawHref)
		}
		href := strings.NewReplacer("[", "%5B", "]", "%5D").Replace(EncodedHref(CompletedHref(TargetHref(strings.Trim(hrefText, " \t\n\v\f\r\x00")))))
		copied["href"] = href
		reason, err := SafeHref(href)
		if err != nil {
			panic(err)
		}
		if reason != "" {
			copied["unsupported"] = reason
		}
		result[link] = copied
	}
	return result
}

var texEscapes = strings.NewReplacer(`\_`, "_", `\#`, "#", `\%`, "%", `\&`, "&", `\~`, "~", `\$`, "$", `\{`, "{", `\}`, "}")

// TargetHref resolves the TeX escapes a link target keeps (\_, \#, \%, \&, \~, \$, \{, \}) to the
// characters hyperref and url accept them for: a DOI written 10.1007/978-1-4684-2001-2\_9 in a
// bibliography names the address ...2001-2_9, not a malformed one. The visible text is not touched.
func TargetHref(href string) string {
	return texEscapes.Replace(href)
}

// The addresses that name one place although their author left out the scheme: a host that begins with www, a mail address and a DOI.
var (
	webHost = regexp.MustCompile(`^(?i:www)(?:\.[A-Za-z0-9-]+){2,}(?:[/?#:].*)?$`)
	// Another host ends in a domain that names no kind of file a paper has beside it, or in any country's before a path.
	domainHost = regexp.MustCompile(`^(?:[A-Za-z0-9-]+\.)+(?:(?:com|org|net|edu|gov|int|io|ai|info)(?:[/?#].*)?|[a-z]{2}/.*)$`)
	mailName   = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$`)
	doiName    = regexp.MustCompile(`^(?i:doi:\s*)?(10\.\d{4,9}/\S+)$`)
	// The same with the slashes of the scheme wrong: mailto://name@host, http:host/path.
	slashedMail = regexp.MustCompile(`^(?i:mailto):/+([^/]+)$`)
	bareScheme  = regexp.MustCompile(`^((?i:https?):)/?([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+(?:[/?#:].*)?)$`)
)

// CompletedHref gives such an address its scheme, or the slashes it lacks: a page would look for www.example.org beside itself, where a PDF reader opens
// the site. So does a host with a web domain (github.com/x, tensorflow.org). Any other address without a scheme could be a file, and stays.
func CompletedHref(href string) string {
	switch {
	case webHost.MatchString(href), domainHost.MatchString(href):
		return "http://" + href
	case mailName.MatchString(href):
		return "mailto:" + href
	case doiName.MatchString(href):
		return doiName.ReplaceAllString(href, "https://doi.org/$1")
	case slashedMail.MatchString(href) && mailName.MatchString(slashedMail.ReplaceAllString(href, "$1")):
		return slashedMail.ReplaceAllString(href, "mailto:$1")
	case bareScheme.MatchString(href):
		return bareScheme.ReplaceAllString(href, "$1//$2")
	}
	return href
}

// EncodedHref is PaperFrontmatter.encoded_href: control characters, space and DEL
// percent-encoded.
func EncodedHref(href string) string {
	return unsafeCharacters.ReplaceAllStringFunc(href, func(character string) string {
		return fmt.Sprintf("%%%02X", character[0])
	})
}

// SafeHref is PaperFrontmatter.safe_href!: "" when the link is safe to follow, else the
// reason no reader can follow it. A malformed mailto target (\href{mailto:}{...}, third
// cohort 718) is malformed like any other unparsable link.
func SafeHref(href string) (string, error) {
	if unsafeCharacters.MatchString(href) {
		return "Unsafe external link characters", nil
	}
	uri, err := rubyuri.Parse(href)
	if invalid, ok := errors.AsType[rubyuri.InvalidURIError](err); ok {
		return "Malformed external link: " + invalid.Message, nil
	}
	if component, ok := errors.AsType[rubyuri.InvalidComponentError](err); ok {
		return "Malformed external link: " + component.Message, nil
	}
	if err != nil {
		return "", err
	}
	scheme := ""
	if uri.Scheme != nil {
		scheme = *uri.Scheme
	}
	if (scheme == "http" || scheme == "https") && uri.Host != nil && uri.Userinfo == nil {
		return "", nil
	}
	opaque := ""
	if uri.Opaque != nil {
		opaque = *uri.Opaque
	}
	if scheme == "mailto" && email.MatchString(opaque) {
		return "", nil
	}
	return "Unsupported external link scheme or target", nil
}
