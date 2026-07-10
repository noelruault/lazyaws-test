package ui

import (
	"strings"
	"testing"

	"github.com/noelruault/lazyaws/apps/aws"
)

func TestS3ObjectsMoveCursor(t *testing.T) {
	base := s3ObjectsState{bucket: "b", objects: []aws.S3Object{{Key: "a"}, {Key: "b"}, {Key: "c"}}}

	if got := s3ObjectsMoveCursor(base, 1).cursor; got != 1 {
		t.Errorf("move down from 0 = %d, want 1", got)
	}
	if got := s3ObjectsMoveCursor(base, -1).cursor; got != 0 {
		t.Errorf("move up from 0 should clamp at 0, got %d", got)
	}

	atEnd := base
	atEnd.cursor = 2
	if got := s3ObjectsMoveCursor(atEnd, 1).cursor; got != 2 {
		t.Errorf("move down at last row should clamp at 2, got %d", got)
	}

	empty := s3ObjectsState{bucket: "b"}
	if got := s3ObjectsMoveCursor(empty, 1).cursor; got != 0 {
		t.Errorf("move on empty listing should stay 0, got %d", got)
	}
}

func TestS3ObjectsDrillDown(t *testing.T) {
	folder := s3ObjectsState{
		bucket:  "b",
		prefix:  "logs/",
		cursor:  1,
		objects: []aws.S3Object{{Key: "logs/a.txt"}, {Key: "logs/2026/", IsFolder: true}},
	}
	got := s3ObjectsDrillDown(folder)
	if got.bucket != "b" || got.prefix != "logs/2026/" || got.cursor != 0 || len(got.objects) != 0 {
		t.Errorf("s3ObjectsDrillDown(folder row) = %+v, want bucket=b prefix=logs/2026/ cursor=0 objects=nil", got)
	}

	file := folder
	file.cursor = 0
	if got := s3ObjectsDrillDown(file); got.prefix != file.prefix || got.cursor != file.cursor || len(got.objects) != len(file.objects) {
		t.Errorf("s3ObjectsDrillDown(file row) should no-op, got %+v, want %+v", got, file)
	}

	outOfRange := folder
	outOfRange.cursor = 5
	if got := s3ObjectsDrillDown(outOfRange); got.prefix != outOfRange.prefix || got.cursor != outOfRange.cursor {
		t.Errorf("s3ObjectsDrillDown(out-of-range cursor) should no-op, got %+v, want %+v", got, outOfRange)
	}
}

func TestS3ObjectsDrillUp(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		want   string
	}{
		{"nested folder pops one segment", "logs/2026/", "logs/"},
		{"top-level folder pops to root", "logs/", ""},
		{"root is a no-op", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := s3ObjectsState{bucket: "b", prefix: tt.prefix, cursor: 3}
			got := s3ObjectsDrillUp(start)
			if got.prefix != tt.want {
				t.Errorf("s3ObjectsDrillUp(%q) prefix = %q, want %q", tt.prefix, got.prefix, tt.want)
			}
			if tt.prefix == "" && (got.bucket != start.bucket || got.cursor != start.cursor) {
				t.Errorf("s3ObjectsDrillUp at root should return state unchanged, got %+v, want %+v", got, start)
			}
		})
	}
}

func TestFormatS3ObjectsHighlightsCursor(t *testing.T) {
	state := s3ObjectsState{
		bucket: "my-bucket",
		prefix: "logs/",
		cursor: 1,
		objects: []aws.S3Object{
			{Key: "logs/2026/", IsFolder: true},
			{Key: "logs/a.txt", Size: 42, StorageClass: "STANDARD", LastModified: "2026-01-01"},
		},
	}
	out := formatS3Objects(state)

	lines := strings.Split(out, "\n")
	var cursorLine, otherLine string
	for _, l := range lines {
		if strings.Contains(l, "a.txt") {
			cursorLine = l
		}
		if strings.Contains(l, "2026/") {
			otherLine = l
		}
	}
	if !strings.HasPrefix(cursorLine, "  >") && !strings.Contains(cursorLine, ">") {
		t.Errorf("cursor row should carry a highlight marker, got %q", cursorLine)
	}
	if strings.Contains(otherLine, ">") {
		t.Errorf("non-cursor row should not carry the highlight marker, got %q", otherLine)
	}
}

func TestFormatS3ObjectsEmpty(t *testing.T) {
	out := formatS3Objects(s3ObjectsState{bucket: "b", prefix: ""})
	if !strings.Contains(out, "(empty)") {
		t.Errorf("empty listing should say so, got %q", out)
	}
}

func TestS3ObjectRowCells(t *testing.T) {
	folder := s3ObjectRowCells(aws.S3Object{Key: "logs/2026/", IsFolder: true}, "logs/")
	if folder[1] != "2026/" {
		t.Errorf("folder name should strip the prefix, got %q", folder[1])
	}

	file := s3ObjectRowCells(aws.S3Object{Key: "logs/a.txt", Size: 1024, StorageClass: "STANDARD"}, "logs/")
	if file[1] != "a.txt" {
		t.Errorf("file name should strip the prefix, got %q", file[1])
	}
	if file[3] != "STANDARD" {
		t.Errorf("file storage class = %q, want STANDARD", file[3])
	}
}
