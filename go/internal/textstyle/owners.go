package textstyle

import "github.com/sarielhp/relatex/internal/stylemodel"

// UnobservedFontEvent is a direct TeX font record (\font\x=cmti10) in the stream.
type UnobservedFontEvent struct {
	Font         int64
	FontName     string
	SizeSP       int64
	FirstChar    int64
	HasFirstChar bool
	HasFontSpec  bool
}

// StreamEvent is the minimal typed view of a collector stream record needed to assign
// unobserved direct-font styles to flow owners.
type StreamEvent struct {
	Kind       string
	SubType    string
	HasEntity  bool
	Entity     any
	Unobserved *UnobservedFontEvent
	Candidate  *FlowCandidate
}

// ResolveUnobservedOwners assigns each flow owner that prints a direct TeX font its inferred style.
func ResolveUnobservedOwners(events []StreamEvent, catalog map[int64]stylemodel.Style) map[any]stylemodel.Style {
	result := map[any]stylemodel.Style{}
	conflicting := map[any]bool{}
	for index, ev := range events {
		if ev.Kind != "font" || ev.SubType != "unobserved" || ev.Unobserved == nil {
			continue
		}
		style, ok := InferUnobservedStyle(ev.Unobserved.Font, ev.Unobserved.FontName, ev.Unobserved.SizeSP, catalog)
		if !ok || !ev.Unobserved.HasFirstChar {
			continue
		}
		expectedEntity, hasEntity := precedingEventEntity(events, index)
		start, role := firstMatchingEventOwner(events, index+1, ev.Unobserved.FirstChar, expectedEntity, hasEntity)
		if start < 0 {
			continue
		}
		applyUnobservedStyle(events[start:], role, style, result, conflicting)
	}
	return result
}

// applyUnobservedStyle gives a font's style to the flow owners printing its first character, up to the
// next unobserved font record.
func applyUnobservedStyle(events []StreamEvent, role any, style stylemodel.Style, result map[any]stylemodel.Style, conflicting map[any]bool) {
	for offset, candEv := range events {
		if candEv.Kind == "font" && candEv.SubType == "unobserved" {
			break
		}
		if candEv.Kind != "flow_candidate" || candEv.Candidate == nil || candEv.Candidate.Role != role {
			continue
		}
		if offset == 0 || typedCandidateHasNoStyles(candEv.Candidate) {
			owner := candEv.Candidate.Owner
			if conflicting[owner] {
				continue
			}
			if known, seen := result[owner]; seen && known != style {
				conflicting[owner] = true
				delete(result, owner)
				continue
			}
			result[owner] = style
		}
	}
}

func precedingEventEntity(events []StreamEvent, before int) (any, bool) {
	for index := before - 1; index >= 0; index-- {
		if events[index].HasEntity {
			return events[index].Entity, true
		}
	}
	return nil, false
}

func firstMatchingEventOwner(events []StreamEvent, start int, firstChar int64, expectedEntity any, hasEntity bool) (int, any) {
	for index := start; index < len(events); index++ {
		ev := events[index]
		if ev.Kind != "flow_candidate" || ev.Candidate == nil {
			continue
		}
		if hasEntity && (!ev.HasEntity || ev.Entity != expectedEntity) {
			continue
		}
		if !typedCandidateHasCharacter(ev.Candidate, firstChar) {
			continue
		}
		return index, ev.Candidate.Role
	}
	return -1, nil
}

func typedCandidateHasNoStyles(candidate *FlowCandidate) bool {
	for _, item := range candidate.Items {
		if item.HasStyle {
			return false
		}
	}
	return true
}

func typedCandidateHasCharacter(candidate *FlowCandidate, character int64) bool {
	for _, item := range candidate.Items {
		if item.HasStyle {
			continue
		}
		for _, printed := range item.Text {
			if int64(printed) == character {
				return true
			}
		}
	}
	return false
}
