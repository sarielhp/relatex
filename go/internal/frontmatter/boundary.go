package frontmatter

// RoleNoProfile reports whether the stream says no profile matched the paper's class.
func RoleNoProfile(records []map[string]any) bool {
	return RoleNoProfileTyped(DecodeStreamData(records))
}

// RoleShadow reads the role-marked front matter of a legacy stream.
func RoleShadow(records []map[string]any) (RoleFront, bool) {
	return RoleShadowTyped(DecodeStreamData(records))
}

// TitleEmails returns the email addresses printed by \maketitle.
func TitleEmails(records []map[string]any) []string {
	return TitleEmailsTyped(DecodeStreamData(records))
}

// DecodeStreamData reads the collector records used to project front matter.
func DecodeStreamData(records []map[string]any) StreamData {
	var data StreamData
	for _, record := range records {
		kind, _ := record["kind"].(string)
		switch {
		case kind == "flow_candidate":
			data.Flows = append(data.Flows, decodeFlowCandidate(record))
		case kind == "font" && record["type"] == "declared":
			style, _ := record["style"].(map[string]any)
			shape, _ := style["shape"].(string)
			data.Fonts = append(data.Fonts, FontRec{
				Font: int64Val(record["font"]), SizeSP: int64Val(style["size_sp"]), Shape: shape,
			})
		case kind == "math":
			mathml, _ := record["mathml"].(string)
			data.Maths = append(data.Maths, MathRec{Formula: int64Val(record["formula"]), MathML: mathml})
		case kind == "role" && record["type"] == "fact":
			fact := decodeRoleFact(record)
			if fact.Role == "profile" {
				data.HasNoProfile = true
			}
			data.RoleFacts = append(data.RoleFacts, fact)
		case kind == "note" && record["type"] == "body":
			data.NoteBodies = append(data.NoteBodies, decodeNoteBody(record))
		}
	}
	return data
}

func decodeFlowCandidate(record map[string]any) FlowCandidate {
	role, _ := record["role"].(string)
	group, _ := record["group"].(string)
	rawItems, _ := record["items"].([]any)
	items := make([]FlowItem, len(rawItems))
	for index, value := range rawItems {
		m, _ := value.(map[string]any)
		itemType, _ := m["type"].(string)
		text, _ := m["text"].(string)
		space, _ := m["space"].(string)
		formula, hasFormula := m["formula"].(int64)
		nmVal := m["note_mark"]
		hasNM := nmVal != nil && nmVal != false
		items[index] = FlowItem{
			Type: itemType, Text: text, Space: space,
			Style: int64Val(m["style"]), Formula: formula, HasFormula: hasFormula,
			NoteMark: int64Val(nmVal), HasNoteMark: hasNM, ExternalLink: int64Val(m["external_link"]),
		}
	}
	return FlowCandidate{Owner: int64Val(record["owner"]), Entity: int64Val(record["entity"]), Role: role, Group: group, Items: items}
}

func decodeRoleFact(record map[string]any) RoleFact {
	profile, hasProfile := record["profile"].(string)
	role, _ := record["role"].(string)
	tap, _ := record["tap"].(string)
	caseStyle, _ := record["case"].(string)
	lines, _ := record["lines"].(string)
	label, _ := record["label"].(string)
	unobs, hasUnobs := record["unobserved"].(string)
	rawSpans, _ := record["spans"].([]any)
	spans := make([]RoleSpanRef, len(rawSpans))
	for index, value := range rawSpans {
		s, _ := value.(map[string]any)
		joins, _ := s["joins"].(bool)
		spans[index] = RoleSpanRef{
			Owner: int64Val(s["owner"]), First: int64Val(s["first"]), Last: int64Val(s["last"]),
			Inst: int64Val(s["inst"]), Call: int64Val(s["call"]), Joins: joins,
		}
	}
	var typed TypedProbe
	if tm, ok := record["typed"].(map[string]any); ok {
		typed.Text, _ = tm["text"].(string)
		typed.Scripts, _ = tm["scripts"].(string)
	}
	return RoleFact{
		Profile: profile, HasProfile: hasProfile, Role: role, Tap: tap, Case: caseStyle,
		Lines: lines, Label: label, Unobserved: unobs, HasUnobserved: hasUnobs,
		Spans: spans, Typed: typed, Beside: groupList(record, "beside"), Behind: groupList(record, "behind"),
	}
}

// groupList is a list of author groups in a role record.
func groupList(record map[string]any, key string) []int64 {
	raw, _ := record[key].([]any)
	groups := make([]int64, len(raw))
	for index, value := range raw {
		groups[index] = int64Val(value)
	}
	return groups
}

func decodeNoteBody(record map[string]any) NoteBodyRec {
	ids, _ := record["marks"].([]any)
	marks := make([]int64, len(ids))
	for index, id := range ids {
		marks[index] = int64Val(id)
	}
	title, _ := record["title"].(bool)
	var printedText string
	if pm, ok := record["printed"].(map[string]any); ok {
		printedText, _ = pm["text"].(string)
	}
	return NoteBodyRec{
		Entity: int64Val(record["entity"]), Parent: int64Val(record["parent"]),
		Marks: marks, Title: title, PrintedText: printedText,
	}
}

func int64Val(value any) int64 {
	number, _ := value.(int64)
	return number
}
