package textstyle

import "github.com/sarielhp/relatex/internal/stylemodel"

// UnobservedFontEvent is a direct TeX font record (\font\x=cmti10) in the stream.
type UnobservedFontEvent = stylemodel.UnobservedFontEvent

// StreamEvent is the minimal typed view of a collector stream record needed to assign
// unobserved direct-font styles to flow owners.
type StreamEvent = stylemodel.StreamEvent

// ResolveUnobservedOwners assigns each flow owner that prints a direct TeX font its inferred style.
func ResolveUnobservedOwners(events []StreamEvent, catalog map[int64]stylemodel.Style) map[any]stylemodel.Style {
	return stylemodel.ResolveUnobservedOwners(events, catalog)
}
