// Package sub wraps the root package.
package sub

import (
	"example.com/repo"
	"github.com/acme/widget"
)

// Thing wraps repo.Runner and a widget.Part.
type Thing struct {
	R *repo.Runner
	P widget.Part
}

// Config configures a Thing.
type Config struct{}
