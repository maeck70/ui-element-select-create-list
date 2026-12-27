package selectcreatelist

import (
	"embed"
	"net/http"
)

//go:embed selectcreatelist.css
var Assets embed.FS

// Handler serves the component's stylesheet (selectcreatelist.css).
func Handler() http.Handler {
	return http.FileServer(http.FS(Assets))
}
