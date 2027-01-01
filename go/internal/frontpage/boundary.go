package frontpage

import (
	"fmt"
	"slices"

	"github.com/sarielhp/relatex/internal/extlinks"
)

// CheckStored checks front matter and standalone decorations read from document.json.
func CheckStored(document map[string]any) error { return asFailure(checkRecord(document, true)) }

// CheckNew checks the same JSON shape, refusing the retired source reader's abstract_source.
func CheckNew(document map[string]any) error { return asFailure(checkRecord(document, false)) }

func checkRecord(document map[string]any, legacy bool) error {
	doc, err := decodeDocumentNodes(document)
	if err != nil {
		return err
	}
	if rows, ok := document["page_decorations"]; ok {
		doc.PageDecorations, err = decodeDecorations(rows)
		if err != nil {
			return err
		}
		doc.HasPageDecorations = true
	}
	if value := document["frontmatter"]; value != nil && value != false {
		doc.Frontmatter, err = decodeFrontmatter(value, legacy)
		if err != nil {
			return err
		}
	}
	return ValidateTyped(doc, func(link ExternalLink) (TextSpanLoc, error) {
		span, err := extlinks.ResolveChecked(document, externalLinkToMap(link))
		if err != nil {
			return TextSpanLoc{}, err
		}
		spanType, _ := span["type"].(string)
		text, _ := span["text"].(string)
		_, cited := span["citation_link"]
		return TextSpanLoc{Type: spanType, Text: text, HasCitationLink: cited}, nil
	})
}

func decodeFrontmatter(value any, legacy bool) (*Frontmatter, error) {
	data, isMap := value.(map[string]any)
	if !isMap {
		return nil, failError(invalidMetadata)
	}
	_, hasLegacy := data[LegacySourceKey]
	if hasLegacy && !legacy {
		return nil, failError("A new front matter record carries the retired source reader's abstract_source")
	}
	role, fields, err := frontFields(data, hasLegacy)
	if err != nil {
		return nil, err
	}
	if !matchKeys(data, fields) {
		return nil, failError(invalidMetadata)
	}
	src, _ := data["source"].(map[string]any)
	path, pathOK := src["path"].(string)
	sha, shaOK := src["sha256"].(string)
	title, titleOK := data["title"].(string)
	if !matchKeys(src, []string{"path", "sha256"}) || !pathOK || !shaOK || !titleOK {
		return nil, failError(invalidMetadata)
	}
	abstract, hasAbstract := data["abstract"]
	abstractText, abstractOK := abstract.(string)
	if hasAbstract && !abstractOK {
		return nil, failError(invalidMetadata)
	}
	authors, err := DecodeAuthors(data["authors"])
	if err != nil {
		return nil, err
	}
	decorations, err := decodeDecorations(data["decorations"])
	if err != nil {
		return nil, err
	}
	links, err := decodeExternalLinks(data["links"])
	if err != nil {
		return nil, err
	}
	status, _ := data["status"].(string)
	fm := &Frontmatter{
		Status: status, Title: title, Authors: authors, Abstract: abstractText, HasAbstract: hasAbstract,
		Source: SourceRef{Path: path, SHA256: sha}, Language: decodeLanguage(data["language"]),
		Decorations: decorations, Links: links, RoleFields: role,
	}
	if raw, hasBlocks := data["title_blocks"]; hasBlocks {
		list, ok := raw.([]any)
		if !ok || len(list) == 0 {
			return nil, failError("Invalid association of the title with its blocks")
		}
		fm.TitleBlocks = anyToStrings(list)
	}
	if raw, marked := data[TitleInferredKey]; marked {
		if raw != true {
			return nil, failError(invalidInferredTitle)
		}
		fm.TitleInferred = true
	}
	if raw, hasBlocks := data["abstract_blocks"]; hasBlocks {
		list, ok := raw.([]any)
		if !ok {
			return nil, failError("Invalid structured AMS abstract association")
		}
		fm.AbstractBlocks, fm.HasAbstractBlocks = anyToStrings(list), true
	}
	return fm, nil
}

func frontFields(data map[string]any, hasLegacy bool) (*RoleFields, []string, error) {
	fields := []string{"status", "title", "authors", "language", "source", "decorations", "links"}
	if _, ok := data["title_blocks"]; ok {
		fields = append(fields, "title_blocks")
	}
	if _, ok := data[TitleInferredKey]; ok {
		fields = append(fields, TitleInferredKey)
	}
	_, hasBlocks := data["abstract_blocks"]
	_, hasAbstract := data["abstract"]
	if hasBlocks || hasAbstract {
		fields = append(fields, "abstract")
	}
	if hasBlocks {
		fields = append(fields, "abstract_blocks")
	}
	if hasLegacy {
		fields = append(fields, LegacySourceKey)
	}
	if raw, ok := data[RoleFieldsKey]; ok {
		role, err := DecodeRoleFields(raw)
		return &role, append(fields, RoleFieldsKey), err
	}
	return nil, fields, nil
}

func decodeDocumentNodes(document map[string]any) (DocumentView, error) {
	doc := DocumentView{Nodes: map[string]DocNode{}}
	if identity, ok := document["identity"].(map[string]any); ok {
		doc.InputSHA256, _ = identity["input_sha256"].(string)
	}
	if order, ok := document["block_order"].([]any); ok {
		doc.HasBlockOrder = true
		doc.BlockOrder = anyToStrings(order)
	}
	rawNodes, _ := document["nodes"].(map[string]any)
	for id, value := range rawNodes {
		node, ok := value.(map[string]any)
		if !ok {
			continue
		}
		spans, err := decodeDocSpans(node["content"])
		if err != nil {
			return DocumentView{}, err
		}
		prov, _ := node["provenance"].(map[string]any)
		doc.Nodes[id] = DocNode{ID: stringField(node, "id"), Type: stringField(node, "type"),
			MathML: stringField(node, "mathml"), InspectionKey: stringField(prov, "inspection_key"), Content: spans}
	}
	return doc, nil
}

func decodeDocSpans(value any) ([]DocSpan, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, nil
	}
	spans := make([]DocSpan, len(list))
	for i, value := range list {
		span, ok := value.(map[string]any)
		if !ok {
			return nil, failError(fmt.Sprintf("expected an object, got %T", value))
		}
		_, cited := span["citation_link"]
		spans[i] = DocSpan{Type: stringField(span, "type"), Text: stringField(span, "text"), Node: stringField(span, "node"), HasCitationLink: cited}
	}
	return spans, nil
}

// DecodeAuthors checks the JSON author shapes before validating email syntax. An empty list is valid.
func DecodeAuthors(value any) ([]Author, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, failError("Missing structured authors")
	}
	if len(list) == 0 {
		return make([]Author, 0), nil
	}
	out := make([]Author, len(list))
	for i, item := range list {
		row, _ := item.(map[string]any)
		name := stringField(row, "name")
		affiliations, okAff := decodeNonEmptyStrings(row["affiliations"])
		emails, okEmail := decodeNonEmptyStrings(row["emails"])
		if !matchKeys(row, []string{"affiliations", "emails", "name"}) || name == "" || !okAff || !okEmail {
			return nil, failError("Invalid structured paper author")
		}
		out[i] = Author{Name: name, Affiliations: affiliations, Emails: emails}
	}
	if err := ValidateAuthorsTyped(out); err != nil {
		return nil, err
	}
	return out, nil
}

// DecodeRoleFields checks and decodes the JSON record of fields typed from role marks.
func DecodeRoleFields(value any) (RoleFields, error) {
	record, _ := value.(map[string]any)
	profile, named := record["profile"].(string)
	list, listed := record["fields"].([]any)
	if !matchKeys(record, []string{"fields", "profile"}) || !named || !listed {
		return RoleFields{}, failError(invalidRoleFields)
	}
	role := RoleFields{Profile: profile, Fields: anyToStrings(list)}
	if err := ValidateRoleFieldsTyped(role); err != nil {
		return RoleFields{}, err
	}
	return role, nil
}

func decodeLanguage(value any) LanguageAssertion {
	m, _ := value.(map[string]any)
	if !matchKeys(m, []string{"reason", "status"}) {
		return LanguageAssertion{}
	}
	return LanguageAssertion{Status: stringField(m, "status"), Reason: stringField(m, "reason")}
}

func decodeNonEmptyStrings(value any) ([]string, bool) {
	list, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := anyToStrings(list)
	return out, !slices.Contains(out, "")
}

func anyToStrings(list []any) []string {
	out := make([]string, len(list))
	for i, value := range list {
		out[i], _ = value.(string)
	}
	return out
}

func stringField(m map[string]any, key string) string {
	text, _ := m[key].(string)
	return text
}

func matchKeys(m map[string]any, names []string) bool {
	if len(m) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := m[name]; !ok {
			return false
		}
	}
	return true
}

// CheckDecorationRecords checks a replacement decoration inventory against a document read as JSON.
func CheckDecorationRecords(document map[string]any, rows []Decoration) error {
	doc, err := decodeDocumentNodes(document)
	if err != nil {
		return asFailure(err)
	}
	return CheckDecorations(rows, doc)
}

// ProjectLinkRecords projects front matter links for documents with retained JSON fields.
func ProjectLinkRecords(root string, declarations []LinkDeclaration, document map[string]any, sourceLinks bool) ([]ExternalLink, error) {
	doc, err := decodeDocumentNodes(document)
	if err != nil {
		return nil, asFailure(err)
	}
	rawLocations, descriptors, err := extlinks.ReadProjectionRecords(root, document, sourceLinks)
	if err != nil {
		return nil, err
	}
	locations := make([]TextSpanLoc, len(rawLocations))
	for i, raw := range rawLocations {
		span, _ := raw["value"].(map[string]any)
		_, cited := span["citation_link"]
		cell, hasCell := raw["cell"]
		index, _ := raw["span"].(int64)
		locations[i] = TextSpanLoc{
			Block: stringField(raw, "block"), Cell: stringField(raw, "cell"), HasCell: hasCell, CellNil: hasCell && cell == nil,
			Span: index, Type: stringField(span, "type"), Text: stringField(span, "text"), HasCitationLink: cited,
		}
	}
	native := make([]NativeLink, len(descriptors))
	for i, raw := range descriptors {
		index, _ := raw["span"].(int64)
		start, hasStart := raw["start"].(int64)
		native[i] = NativeLink{Block: stringField(raw, "block"), Cell: stringField(raw, "cell"), HasCell: raw["cell"] != nil,
			Span: index, Start: start, HasStart: hasStart, Text: stringField(raw, "text")}
	}
	return ProjectLinksTyped(declarations, doc, locations, native, sourceLinks)
}
