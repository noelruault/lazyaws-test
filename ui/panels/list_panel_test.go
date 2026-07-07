package panels

import "testing"

// clamp is the only branching logic in list_panel.go worth a check:
// cursor must stay in [0, Len-1], and collapse to 0 on an empty list.
func TestListPanelSetSelectedLineIdxClamps(t *testing.T) {
	p := &ListPanel[int]{List: NewFilteredList[int]()}
	p.List.SetItems([]int{1, 2, 3})

	cases := []struct{ in, want int }{
		{-5, 0}, {0, 0}, {2, 2}, {3, 2}, {99, 2},
	}
	for _, c := range cases {
		p.SetSelectedLineIdx(c.in)
		if p.SelectedIdx != c.want {
			t.Errorf("SetSelectedLineIdx(%d) = %d, want %d", c.in, p.SelectedIdx, c.want)
		}
	}

	// next/prev move by one and stay clamped at the ends
	p.SetSelectedLineIdx(2)
	p.SelectNextLine()
	if p.SelectedIdx != 2 {
		t.Errorf("SelectNextLine past end = %d, want 2", p.SelectedIdx)
	}
	p.SelectPrevLine()
	if p.SelectedIdx != 1 {
		t.Errorf("SelectPrevLine = %d, want 1", p.SelectedIdx)
	}

	// empty list collapses selection to 0
	p.List.SetItems(nil)
	p.SetSelectedLineIdx(5)
	if p.SelectedIdx != 0 {
		t.Errorf("empty-list SelectedIdx = %d, want 0", p.SelectedIdx)
	}
}
