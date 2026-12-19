package figures

// CaptionGroups associates the direct children of a float with their
// caption. A single caption covers the float. Multiple captions must
// consistently open or close groups of content, with no empty group.
// An empty map leaves an ambiguous float unnamed. A nil map means there
// are no captions.
func CaptionGroups(children []string, isCaption func(string) bool) map[string]string {
	var captions []int
	for i, child := range children {
		if isCaption(child) {
			captions = append(captions, i)
		}
	}
	if len(captions) == 0 {
		return nil
	}
	groups := map[string]string{}
	if len(captions) == 1 {
		for _, child := range children {
			groups[child] = children[captions[0]]
		}
		return groups
	}
	leading := captions[0] == 0
	if leading == (captions[len(captions)-1] == len(children)-1) {
		return groups
	}
	for i, at := range captions {
		if i > 0 && captions[i-1]+1 == at {
			return map[string]string{}
		}
		start, end := captionBounds(captions, i, leading, len(children))
		for _, child := range children[start:end] {
			groups[child] = children[at]
		}
	}
	return groups
}

func captionBounds(captions []int, i int, leading bool, length int) (int, int) {
	at := captions[i]
	start, end := 0, length
	if leading {
		start = at
		if i+1 < len(captions) {
			end = captions[i+1]
		}
	} else {
		end = at + 1
		if i > 0 {
			start = captions[i-1] + 1
		}
	}
	return start, end
}
