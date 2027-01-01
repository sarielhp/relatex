package programlevels

import (
	"slices"
	"testing"
)

func TestLevelsFollowTheIndentation(t *testing.T) {
	lines := []Line{{"Input: a list", 0}, {"for each $ do", 1}, {"read it", 2}, {"if $ then", 2.2}, {"stop", 3.5}, {"return", 1}}
	levels := Of(lines)
	if want := []int{0, 1, 2, 2, 3, 1}; !slices.Equal(levels, want) {
		t.Errorf("levels %v, want %v", levels, want)
	}
	if !Needed(lines, levels) {
		t.Error("no word ends the blocks, and the levels are not needed")
	}
}

func TestPrintedEndsSayTheLevels(t *testing.T) {
	lines := []Line{{"while $ do", 0}, {"wait", 1}, {"end while", 0}}
	if Needed(lines, Of(lines)) {
		t.Error("levels needed beside a printed end")
	}
}

func TestLinesSetInWithoutABlockHaveNoLevelsToSay(t *testing.T) {
	lines := []Line{{"a sum", 0}, {"its terms", 1}}
	if Needed(lines, Of(lines)) {
		t.Error("levels needed without a word that opens a block")
	}
}

func TestWordsLeaveOutTheNumber(t *testing.T) {
	if got := Words(" 12: for $ do"); got != "for $ do" {
		t.Errorf("words %q", got)
	}
}
