package frontpage

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/omap"
)

var (
	// BraceList is a brace list of e-mails, "{jiaq, says, lkai}@dtu.dk": the local parts, the domain.
	BraceList = rx(`\{([^{}@]*)\}\s*@([\pL\pN-]+(?:\.[\pL\pN-]+)+)`)
	// BraceMember splits a list's local parts.
	BraceMember = rx(`[^\s,;{}]+`)
)

// LinkDeclaration is a declared href + text pair to bind to observed inline content.
type LinkDeclaration struct {
	Href string
	Text string
}

// TextSpanLoc describes one text span location in a block or table cell.
type TextSpanLoc struct {
	Block           string
	Cell            string
	HasCell         bool
	CellNil         bool
	Span            int64
	Type            string
	Text            string
	HasCitationLink bool
}

// NativeLink describes one native external link observed in the document.
type NativeLink struct {
	Block    string
	Cell     string
	HasCell  bool
	Span     int64
	Start    int64
	HasStart bool
	Text     string
}

// ExternalLink is one projected or retained frontmatter external link.
type ExternalLink struct {
	ID          string
	Href        string
	Text        string
	MathNode    string
	HasMathNode bool
	Block       string
	Cell        string
	HasCell     bool
	CellNil     bool
	Span        int64
	Start       int64
	HasStart    bool
	Invalid     bool
	InvalidPos  bool
}

// SpanResolver resolves a text ExternalLink to its observed TextSpanLoc in the document.
type SpanResolver func(link ExternalLink) (TextSpanLoc, error)

// EmailDeclarationsTyped builds mailto LinkDeclarations from typed authors.
func EmailDeclarationsTyped(authors []Author) ([]LinkDeclaration, error) {
	declarations := []LinkDeclaration{}
	for _, author := range authors {
		for _, address := range author.Emails {
			if !Email.MatchString(address) {
				return nil, failError("Unsupported author email")
			}
			declarations = append(declarations, LinkDeclaration{Href: "mailto:" + address, Text: address})
		}
	}
	return declarations, nil
}

// ProjectLinksTyped binds declared links to observed math nodes or text spans.
func ProjectLinksTyped(declarations []LinkDeclaration, doc DocumentView, locs []TextSpanLoc, native []NativeLink, sourceLinks bool) ([]ExternalLink, error) {
	projected := []ExternalLink{}
	for _, decl := range uniqueDecls(declarations) {
		if err := checkHref(decl.Href); err != nil {
			return nil, err
		}
		mathMatches, err := mathLinksTyped(decl, doc)
		if err != nil {
			return nil, err
		}
		textMatches, err := textLinksTyped(decl, doc, locs)
		if err != nil {
			return nil, err
		}
		matches := slices.Concat(mathMatches, textMatches)
		if len(matches) == 0 {
			matches, err = braceLinksTyped(decl, doc, locs)
			if err != nil {
				return nil, err
			}
		}
		if len(matches) == 0 {
			return nil, failError("Source link has no exact observed inline payload")
		}
		projected = append(projected, matches...)
	}
	if !sourceLinks {
		projected = slices.DeleteFunc(projected, func(link ExternalLink) bool {
			return slices.ContainsFunc(native, func(obs NativeLink) bool { return coversTyped(obs, link) })
		})
	}
	type indexedLink struct {
		link ExternalLink
		loc  []int
	}
	items := make([]indexedLink, len(projected))
	for index, link := range projected {
		items[index] = indexedLink{link: link, loc: linkLocationTyped(link, doc)}
	}
	slices.SortStableFunc(items, func(a, b indexedLink) int {
		return slices.Compare(a.loc, b.loc)
	})
	result := make([]ExternalLink, len(items))
	for index, item := range items {
		result[index] = item.link
	}
	return result, nil
}

func checkHref(href string) error {
	reason, err := links.SafeHref(href)
	if err != nil {
		return err
	}
	if reason != "" {
		return failError(reason)
	}
	return nil
}

func uniqueDecls(values []LinkDeclaration) []LinkDeclaration {
	result := []LinkDeclaration{}
	for _, value := range values {
		if !slices.Contains(result, value) {
			result = append(result, value)
		}
	}
	return result
}

func coversTyped(native NativeLink, link ExternalLink) bool {
	if native.Block != link.Block || native.Span != link.Span {
		return false
	}
	nativeCell := native.Cell
	linkCell := link.Cell
	if !native.HasCell {
		nativeCell = ""
	}
	if !link.HasCell || link.CellNil {
		linkCell = ""
	}
	if nativeCell != linkCell || (native.HasCell && nativeCell != "") != (link.HasCell && !link.CellNil && linkCell != "") {
		return false
	}
	if !native.HasStart || !link.HasStart {
		return true
	}
	return native.Start <= link.Start &&
		link.Start+int64(len([]rune(link.Text))) <= native.Start+int64(len([]rune(native.Text)))
}

func mathLinksTyped(decl LinkDeclaration, doc DocumentView) ([]ExternalLink, error) {
	keys := make([]string, 0, len(doc.Nodes))
	for key := range doc.Nodes {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	result := []ExternalLink{}
	for _, id := range keys {
		item := doc.Nodes[id]
		if item.Type != "math" {
			continue
		}
		text, err := extlinks.MathTextOf(item.MathML)
		if err != nil {
			return nil, err
		}
		if text != decl.Text {
			continue
		}
		linkID, err := IdentifierTyped(doc.InputSHA256, "external-link", []any{decl.Href, item.ID})
		if err != nil {
			return nil, err
		}
		result = append(result, ExternalLink{
			ID: linkID, Href: decl.Href, Text: decl.Text,
			MathNode: item.ID, HasMathNode: true,
		})
	}
	return result, nil
}

func textLinksTyped(decl LinkDeclaration, doc DocumentView, locs []TextSpanLoc) ([]ExternalLink, error) {
	if !doc.HasBlockOrder {
		return nil, nil
	}
	label := []rune(decl.Text)
	if len(label) == 0 {
		return nil, failError("Source link has an empty label")
	}
	result := []ExternalLink{}
	for _, loc := range locs {
		if loc.Type != "text" {
			continue
		}
		text := []rune(loc.Text)
		for _, start := range occurrences(text, label) {
			if strings.HasPrefix(decl.Href, "mailto:") && insideAddress(text, start, start+len(label)) {
				continue
			}
			if loc.HasCitationLink {
				return nil, failError("External link overlaps an internal citation link")
			}
			key := []any{decl.Href, loc.Block}
			if loc.HasCell && !loc.CellNil {
				key = append(key, loc.Cell)
			}
			key = append(key, loc.Span, int64(start))
			linkID, err := IdentifierTyped(doc.InputSHA256, "external-link", key)
			if err != nil {
				return nil, err
			}
			result = append(result, ExternalLink{
				ID: linkID, Href: decl.Href, Text: decl.Text,
				Block: loc.Block, Cell: loc.Cell, HasCell: loc.HasCell, CellNil: loc.CellNil,
				Span: loc.Span, Start: int64(start), HasStart: true,
			})
		}
	}
	return result, nil
}

// insideAddress: what stands at the two sides makes a longer address of it, another's (joann@x.org for ann@x.org).
func insideAddress(text []rune, start, end int) bool {
	letter := func(at int) bool {
		return at >= 0 && at < len(text) && (unicode.IsLetter(text[at]) || unicode.IsDigit(text[at]))
	}
	sign := func(at int, signs string) bool {
		return at >= 0 && at < len(text) && strings.ContainsRune(signs, text[at])
	}
	return letter(start-1) || sign(start-1, "._+-!'%~") && letter(start-2) || letter(end) || sign(end, ".-") && letter(end+1)
}

func braceLinksTyped(decl LinkDeclaration, doc DocumentView, locs []TextSpanLoc) ([]ExternalLink, error) {
	address := strings.TrimPrefix(decl.Href, "mailto:")
	local, domain, found := strings.Cut(address, "@")
	if !doc.HasBlockOrder || !found {
		return nil, nil
	}
	result := []ExternalLink{}
	for _, loc := range locs {
		if loc.Type != "text" {
			continue
		}
		matches, err := braceLinksInSpan(decl.Href, local, domain, doc.InputSHA256, loc)
		if err != nil {
			return nil, err
		}
		result = append(result, matches...)
	}
	return result, nil
}

func braceLinksInSpan(href, local, domain, inputSHA256 string, loc TextSpanLoc) ([]ExternalLink, error) {
	result := []ExternalLink{}
	for _, list := range BraceList.FindAllStringSubmatchIndex(loc.Text, -1) {
		if loc.Text[list[4]:list[5]] != domain {
			continue
		}
		for _, member := range BraceMember.FindAllStringIndex(loc.Text[list[2]:list[3]], -1) {
			if loc.Text[list[2]+member[0]:list[2]+member[1]] != local {
				continue
			}
			start := int64(utf8.RuneCountInString(loc.Text[:list[2]+member[0]]))
			key := []any{href, loc.Block}
			if loc.HasCell && !loc.CellNil {
				key = append(key, loc.Cell)
			}
			key = append(key, loc.Span, start)
			linkID, err := IdentifierTyped(inputSHA256, "external-link", key)
			if err != nil {
				return nil, err
			}
			result = append(result, ExternalLink{
				ID: linkID, Href: href, Text: local,
				Block: loc.Block, Cell: loc.Cell, HasCell: loc.HasCell, CellNil: loc.CellNil,
				Span: loc.Span, Start: start, HasStart: true,
			})
		}
	}
	return result, nil
}

func occurrences(text, label []rune) []int {
	result := []int{}
	for cursor := 0; ; {
		start := runeIndex(text, label, cursor)
		if start < 0 {
			return result
		}
		result = append(result, start)
		cursor = start + len(label)
	}
}

func linkLocationTyped(link ExternalLink, doc DocumentView) []int {
	if !link.HasMathNode {
		return []int{slices.Index(doc.BlockOrder, link.Block), int(link.Span), int(link.Start)}
	}
	for index, blockID := range doc.BlockOrder {
		node := doc.Nodes[blockID]
		for position, span := range node.Content {
			if span.Node == link.MathNode {
				return []int{index, position, 0}
			}
		}
	}
	return []int{0, 0, 0}
}

func validateLinksTyped(links []ExternalLink, doc DocumentView, resolveSpan SpanResolver) error {
	seenOwners := map[string]bool{}
	seenIDs := map[string]bool{}
	for _, link := range links {
		if link.Invalid || !nodeID.MatchString(link.ID) || link.Text == "" {
			return failError("Invalid retained external link")
		}
		if err := checkHref(link.Href); err != nil {
			return err
		}
		keyVals := linkIdentityKey(link)
		wantID, err := IdentifierTyped(doc.InputSHA256, "external-link", keyVals)
		if err != nil {
			return err
		}
		if link.ID != wantID {
			return failError("External-link identity binding differs")
		}
		if err := validateLinkPayloadTyped(link, doc, resolveSpan); err != nil {
			return err
		}
		ownerKey := inspect(keyVals[1:])
		if seenOwners[ownerKey] {
			return failError("Ambiguous external-link ownership")
		}
		seenOwners[ownerKey] = true
		if seenIDs[link.ID] {
			return failError("Duplicate external-link identity")
		}
		seenIDs[link.ID] = true
	}
	return validateTextLinkRangesTyped(links)
}

func linkIdentityKey(link ExternalLink) []any {
	if link.HasMathNode {
		return []any{link.Href, link.MathNode}
	}
	if link.HasCell {
		var cell any = link.Cell
		if link.CellNil {
			cell = nil
		}
		return []any{link.Href, link.Block, cell, link.Span, link.Start}
	}
	return []any{link.Href, link.Block, link.Span, link.Start}
}

func validateLinkPayloadTyped(link ExternalLink, doc DocumentView, resolveSpan SpanResolver) error {
	if link.HasMathNode {
		return validateMathLinkPayload(link, doc)
	}
	if link.InvalidPos || !slices.Contains(doc.BlockOrder, link.Block) || link.Span < 0 || link.Start < 0 {
		return failError("Invalid external text link position")
	}
	if resolveSpan == nil {
		return failError("External link payload differs from observed text span")
	}
	span, err := resolveSpan(link)
	if err != nil {
		return err
	}
	if span.Type != "text" || span.HasCitationLink || !substringAt([]rune(span.Text), link.Start, []rune(link.Text)) {
		return failError("External link payload differs from observed text span")
	}
	return nil
}

// validateMathLinkPayload checks a math-node link's observed text against the node it names.
func validateMathLinkPayload(link ExternalLink, doc DocumentView) error {
	item, err := lookupNode(doc, link.MathNode)
	if err != nil {
		return err
	}
	if item.Type == "math" {
		text, err := extlinks.MathTextOf(item.MathML)
		if err != nil {
			return err
		}
		if text == link.Text {
			return nil
		}
	}
	return failError("External link payload differs from observed math text")
}

func substringAt(text []rune, start int64, label []rune) bool {
	if start < 0 || start > int64(len(text)) {
		return false
	}
	tail := text[start:]
	return len(label) <= len(tail) && slices.Equal(tail[:len(label)], label)
}

func validateTextLinkRangesTyped(links []ExternalLink) error {
	type rangeKey struct {
		block   string
		cell    string
		hasCell bool
		span    int64
	}
	groups := omap.New[rangeKey, []ExternalLink]()
	for _, link := range links {
		if link.HasMathNode {
			continue
		}
		rk := rangeKey{link.Block, link.Cell, link.HasCell && !link.CellNil, link.Span}
		rows, _ := groups.Get(rk)
		groups.Set(rk, append(rows, link))
	}
	var rangeErr error
	groups.Each(func(_ rangeKey, rows []ExternalLink) {
		if rangeErr != nil {
			return
		}
		sorted := slices.Clone(rows)
		slices.SortStableFunc(sorted, func(a, b ExternalLink) int { return int(a.Start - b.Start) })
		ending := int64(0)
		for _, row := range sorted {
			if row.Start < ending {
				rangeErr = failError("Overlapping external text links")
				return
			}
			ending = row.Start + int64(len([]rune(row.Text)))
		}
	})
	return rangeErr
}
