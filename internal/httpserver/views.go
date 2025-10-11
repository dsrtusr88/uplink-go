package httpserver

import "embed"

//go:embed views/*.tmpl
var viewsFS embed.FS
