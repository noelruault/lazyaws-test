package ui

import (
	"fmt"
	"strings"
	"testing"
)

func TestRenderListWindow(t *testing.T) {
	makeRows := func(n int) []listRow {
		rows := make([]listRow, n)
		for i := range rows {
			rows[i] = listRow{ID: fmt.Sprintf("id%d", i), Label: fmt.Sprintf("row%d", i)}
		}
		return rows
	}

	tests := []struct {
		name       string
		rows       []listRow
		cursor     int
		height     int
		wantLines  int
		wantCursor string // label expected on the marked row, empty for no mark
		wantFooter string // expected "showing a-b of N" line, empty for none
	}{
		{name: "empty list", rows: nil, cursor: 0, height: 3, wantLines: 0},
		{name: "list shorter than window", rows: makeRows(2), cursor: 1, height: 5, wantLines: 2, wantCursor: "row1"},
		{name: "cursor top", rows: makeRows(10), cursor: 0, height: 3, wantLines: 4, wantCursor: "row0", wantFooter: "showing 1-3 of 10"},
		{name: "cursor middle", rows: makeRows(10), cursor: 5, height: 3, wantLines: 4, wantCursor: "row5", wantFooter: "showing 5-7 of 10"},
		{name: "cursor bottom", rows: makeRows(10), cursor: 9, height: 3, wantLines: 4, wantCursor: "row9", wantFooter: "showing 8-10 of 10"},
		{name: "no cursor mark", rows: makeRows(10), cursor: -1, height: 3, wantLines: 4, wantFooter: "showing 1-3 of 10"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := renderListWindow(tt.rows, tt.cursor, tt.height)
			if len(lines) != tt.wantLines {
				t.Fatalf("len(lines) = %d, want %d\n%s", len(lines), tt.wantLines, strings.Join(lines, "\n"))
			}
			joined := strings.Join(lines, "\n")
			if tt.wantCursor != "" && !strings.Contains(joined, "→ "+tt.wantCursor) {
				t.Errorf("cursor mark on %q missing in:\n%s", tt.wantCursor, joined)
			}
			if tt.wantCursor == "" && strings.Contains(joined, "→ ") {
				t.Errorf("unexpected cursor mark in:\n%s", joined)
			}
			if tt.wantFooter != "" && !strings.Contains(joined, tt.wantFooter) {
				t.Errorf("footer %q missing in:\n%s", tt.wantFooter, joined)
			}
			if tt.wantFooter == "" && strings.Contains(joined, "showing") {
				t.Errorf("unexpected footer in:\n%s", joined)
			}
		})
	}
}
