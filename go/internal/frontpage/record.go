// Package frontpage is the typed front matter record (document.json "frontmatter") without any reading of the source:
// its shape and validation, the page decorations the collector observed, the links of the typed e-mails bound to the
// text that prints them, the abstract bound to its observed blocks, and the language assertion.
package frontpage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/fold"
	"github.com/sarielhp/relatex/internal/stagefail"
	"golang.org/x/text/unicode/norm"
)

// RoleFieldsKey is the front matter's record of the fields the role marks typed as role text: {profile, fields}.
const RoleFieldsKey = "role_fields"

// TitleInferredKey is true in a record whose title no role marks: the document prints it in large letters by hand.
const TitleInferredKey = "title_inferred"

// LegacySourceKey is the source-bound abstract the retired source reader wrote beside abstract_blocks.
const LegacySourceKey = "abstract_source"

const rubySpace = " \t\n\v\f\r\x00"

const (
	invalidMetadata = "Invalid source-bound paper metadata"
	// An inferred title stands alone in a record: no role gave the document its authors or its abstract.
	invalidInferredTitle = "Invalid record of a title set by hand"
	invalidRoleFields    = "Invalid record of the front matter fields typed from role marks"
)

// RoleTypedFields are the front matter fields a role_fields record may name.
var RoleTypedFields = []string{"title", "authors", "affiliations", "emails", "abstract"}

var (
	nodeID     = regexp.MustCompile(`\An-[0-9a-f]{64}\z`)
	sourcePath = regexp.MustCompile(`\A[^/][^\x00]*\z`)
	// Email is a typed e-mail address.
	Email = regexp.MustCompile(`\A[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\z`)
)

// LookupError signals a missing node or lookup key.
type LookupError struct {
	Key any
}

func (e LookupError) Error() string { return "key not found: " + inspect(e.Key) }

// LanguageAssertion is the typed language assertion of a frontmatter record.
type LanguageAssertion struct {
	Status string
	Reason string
}

// DefaultLanguage is the unavailable language assertion (PaperFrontmatter::LANGUAGE).
var DefaultLanguage = LanguageAssertion{
	Status: "unavailable",
	Reason: "No supported literal language declaration collected",
}

// Author is a typed frontmatter author entry.
type Author struct {
	Name         string
	Affiliations []string
	Emails       []string
}

// SourceRef is the typed source binding of a frontmatter record.
type SourceRef struct {
	Path   string
	SHA256 string
}

// RoleFields names the profile and fields typed from role marks.
type RoleFields struct {
	Profile string
	Fields  []string
}

// DocSpan is one typed inline span in a document node.
type DocSpan struct {
	Type            string
	Text            string
	Node            string
	HasCitationLink bool
}

// DocNode is one typed node in a document.
type DocNode struct {
	ID            string
	Type          string
	MathML        string
	InspectionKey string
	Content       []DocSpan
}

// Frontmatter is the typed frontmatter record of document.json.
type Frontmatter struct {
	Status            string
	Title             string
	TitleBlocks       []string // the blocks that print the title, from TeX's title role; none when no block prints it alone
	TitleInferred     bool     // the title is set by hand, in no role: it is read from the size and the place of its blocks (decision 216)
	Authors           []Author
	Abstract          string
	HasAbstract       bool
	AbstractBlocks    []string
	HasAbstractBlocks bool
	Language          LanguageAssertion
	Source            SourceRef
	Decorations       []Decoration
	Links             []ExternalLink
	RoleFields        *RoleFields
}

// DocumentView is the typed projection of document.json used by frontpage.
type DocumentView struct {
	InputSHA256        string
	BlockOrder         []string
	HasBlockOrder      bool
	Nodes              map[string]DocNode
	Frontmatter        *Frontmatter
	PageDecorations    []Decoration
	HasPageDecorations bool
}

// IdentifierTyped computes 'n-' + SHA-256 of JSON.generate([inputSHA256, scope, key]).
func IdentifierTyped(inputSHA256, scope string, key any) (string, error) {
	data, err := canonjson.Marshal([]any{inputSHA256, scope, key})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "n-" + hex.EncodeToString(sum[:]), nil
}

// ValidateTyped validates page decorations and frontmatter on a typed DocumentView.
func ValidateTyped(doc DocumentView, resolveSpan SpanResolver) error {
	if doc.HasPageDecorations {
		if err := validateDecorationsTyped(doc.PageDecorations, doc); err != nil {
			return err
		}
	}
	if doc.Frontmatter == nil {
		return nil
	}
	fm := doc.Frontmatter
	if !validMetadataTyped(*fm, doc) {
		return failError(invalidMetadata)
	}
	if fm.RoleFields != nil {
		if err := ValidateRoleFieldsTyped(*fm.RoleFields); err != nil {
			return err
		}
	}
	if err := ValidateAuthorsTyped(fm.Authors); err != nil {
		return err
	}
	if err := validateTitleBlocks(fm.TitleBlocks, doc); err != nil {
		return err
	}
	if fm.TitleInferred && !inferredAlone(*fm) {
		return failError(invalidInferredTitle)
	}
	if fm.HasAbstractBlocks {
		if err := validateAbstractBlocksTyped(*fm, doc); err != nil {
			return err
		}
	}
	if fm.Language != DefaultLanguage {
		return failError("Unsupported metadata language assertion")
	}
	if err := validateDecorationsTyped(fm.Decorations, doc); err != nil {
		return err
	}
	return validateLinksTyped(fm.Links, doc, resolveSpan)
}

// CheckProduced validates a typed record in the order used for its new JSON form.
func CheckProduced(doc DocumentView, resolveSpan SpanResolver) error {
	doc.PageDecorations = NormalizeProducedDecorations(doc.PageDecorations)
	if fm := doc.Frontmatter; fm != nil {
		if err := roleFieldsError(fm.RoleFields); err != nil {
			return asFailure(err)
		}
		if fm.HasAbstractBlocks && !fm.HasAbstract {
			return asFailure(failError(invalidMetadata))
		}
		if slices.ContainsFunc(fm.Authors, func(author Author) bool { return !validAuthorShape(author) }) {
			return asFailure(failError("Invalid structured paper author"))
		}
		if err := ValidateAuthorsTyped(fm.Authors); err != nil {
			return asFailure(err)
		}
		encoded := *fm
		encoded.Decorations = NormalizeProducedDecorations(fm.Decorations)
		encoded.Links = producedLinks(fm.Links)
		doc.Frontmatter = &encoded
	}
	return asFailure(ValidateTyped(doc, resolveSpan))
}

// roleFieldsError validates the role-typed fields when the front matter has them.
func roleFieldsError(fields *RoleFields) error {
	if fields == nil {
		return nil
	}
	return ValidateRoleFieldsTyped(*fields)
}

// CheckDecorations validates standalone decorations against the document.
func CheckDecorations(decorations []Decoration, doc DocumentView) error {
	return validateDecorationsTyped(decorations, doc)
}

func asFailure(err error) error {
	if err == nil {
		return nil
	}
	if failure, ok := errors.AsType[stagefail.Failure](err); ok {
		return failure
	}
	var lookup LookupError
	return stagefail.Failure{Message: err.Error(), Lookup: errors.As(err, &lookup)}
}

func validMetadataTyped(fm Frontmatter, doc DocumentView) bool {
	if fm.Status != "source_bound" || fm.Title == "" {
		return false
	}
	if fm.HasAbstract && fm.Abstract == "" {
		return false
	}
	if fm.Source.SHA256 != doc.InputSHA256 {
		return false
	}
	return sourcePath.MatchString(fm.Source.Path) && !slices.Contains(rubySplit(fm.Source.Path, "/"), "..")
}

// ValidateAuthorsTyped checks typed authors: non-empty names, non-empty affiliations/emails, valid email syntax.
// An empty list is valid: the title is typed alone when every author is declared lost.
func ValidateAuthorsTyped(authors []Author) error {
	for _, author := range authors {
		if !validAuthorShape(author) {
			return failError("Invalid structured paper author")
		}
		for _, address := range author.Emails {
			if !Email.MatchString(address) {
				return failError("Invalid metadata email")
			}
		}
	}
	return nil
}

func validAuthorShape(author Author) bool {
	return author.Name != "" && !hasEmptyString(author.Affiliations) && !hasEmptyString(author.Emails)
}

func hasEmptyString(values []string) bool {
	return slices.Contains(values, "")
}

// ValidateRoleFieldsTyped checks that RoleFields names a profile and distinct allowed fields.
func ValidateRoleFieldsTyped(rf RoleFields) error {
	if rf.Profile == "" || len(rf.Fields) == 0 {
		return failError(invalidRoleFields)
	}
	seen := map[string]bool{}
	for _, name := range rf.Fields {
		if !slices.Contains(RoleTypedFields, name) || seen[name] {
			return failError(invalidRoleFields)
		}
		seen[name] = true
	}
	return nil
}

func rubySplit(text, separator string) []string {
	parts := strings.Split(text, separator)
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func lookupNode(doc DocumentView, id string) (DocNode, error) {
	item, ok := doc.Nodes[id]
	if !ok {
		return DocNode{}, LookupError{Key: id}
	}
	return item, nil
}

func inspect(value any) string {
	data, err := canonjson.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(data)
}

func stripSpace(text string) string { return strings.Trim(text, rubySpace) }

func rx(pattern string) *regexp.Regexp { return regexp.MustCompile(pattern) }

func nfc(text string) string  { return norm.NFC.String(text) }
func nfkc(text string) string { return norm.NFKC.String(text) }

func runeIndex(text, label []rune, cursor int) int {
	for start := cursor; start+len(label) <= len(text); start++ {
		if slices.Equal(text[start:start+len(label)], label) {
			return start
		}
	}
	return -1
}

func squeezeSpace(text, replacement string) string { return fold.SqueezeASCIISpace(text, replacement) }

type failError string

func (e failError) Error() string { return string(e) }

// inferredAlone reports whether a record with an inferred title names its blocks and holds nothing a role would have given it.
func inferredAlone(fm Frontmatter) bool {
	return len(fm.TitleBlocks) > 0 && len(fm.Authors) == 0 && !fm.HasAbstract && !fm.HasAbstractBlocks && fm.RoleFields == nil
}

// validateTitleBlocks: the title's blocks are blocks of the text, each once, and a paragraph opens them.
func validateTitleBlocks(blocks []string, doc DocumentView) error {
	for index, id := range blocks {
		if !slices.Contains(doc.BlockOrder, id) || slices.Contains(blocks[:index], id) || index == 0 && doc.Nodes[id].Type != "paragraph" {
			return failError("Invalid association of the title with its blocks")
		}
	}
	return nil
}
