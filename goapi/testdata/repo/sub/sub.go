// Package sub wraps the root package.
package sub

import (
	"net/http"

	"example.com/repo"
	acmehttp "github.com/acme/transport/http"
	"github.com/acme/widget"
)

var (
	_ http.Handler
	_ acmehttp.Client
)

// Thing wraps repo.Runner and a widget.Part.
type Thing struct {
	R *repo.Runner
	P widget.Part
}

// Config configures a Thing.
type Config struct{}
