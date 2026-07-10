// Package types holds shared UI types. Ported from lazydocker's pkg/gui/types (MIT, © 2018 Jesse Duffield).
package types

type MenuItem struct {
	Label string

	// alternative to Label. Allows specifying columns which will be auto-aligned
	LabelColumns []string

	OnPress func() error

	// Only applies when Label is used
	OpensMenu bool
}
