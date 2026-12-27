package main

import (
	"embed"
	"log"
	"net/http"
	"os"

	"select-create-list/components/selectcreatelist"
	"select-create-list/internal/store"
	"select-create-list/templates"
)

//go:embed static/app.css static/htmx.min.js
var staticFS embed.FS

const (
	workspaceID    = "models-workspace"
	modelsWidgetID = "car-models-widget"
	colorsWidgetID = "color-codes-widget"
)

type app struct {
	store *store.Store
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}

	s, err := openStore(dataDir)
	if err != nil {
		log.Fatalf("failed to initialize store: %v", err)
	}

	a := &app{store: s}
	mux := a.routes()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	addr := ":" + port
	log.Printf("listening on http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func (a *app) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.handleHome)

	a.registerModelRoutes(mux)
	a.registerColorRoutes(mux)

	mux.Handle("GET /static/selectcreatelist/", http.StripPrefix("/static/selectcreatelist/", selectcreatelist.Handler()))
	mux.Handle("GET /static/", http.FileServer(http.FS(staticFS)))
	return mux
}

func (a *app) handleHome(w http.ResponseWriter, r *http.Request) {
	makes := a.store.Makes()
	if len(makes) == 0 {
		http.Error(w, "no car makes configured in catalog.json", http.StatusInternalServerError)
		return
	}

	activeMake := r.URL.Query().Get("make")
	if !a.store.HasMake(activeMake) {
		activeMake = makes[0]
	}

	activeModel := ""
	if reqModel := r.URL.Query().Get("model"); reqModel != "" {
		if canonical, ok := a.store.FindSelectedModel(activeMake, reqModel); ok {
			activeModel = canonical
		}
	}

	modelWidget, err := a.modelWidgetProps(activeMake, activeModel, "")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var colorWidget selectcreatelist.Props
	if activeModel != "" {
		colorWidget, err = a.colorWidgetProps(activeMake, activeModel, "")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	ws := templates.WorkspaceProps{
		ActiveMake:  activeMake,
		ActiveModel: activeModel,
		ModelWidget: modelWidget,
		ColorWidget: colorWidget,
	}

	isHTMXWorkspaceSwap := r.Header.Get("HX-Request") == "true" &&
		r.Header.Get("HX-History-Restore-Request") != "true" &&
		r.Header.Get("HX-Target") == workspaceID

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if isHTMXWorkspaceSwap {
		if err := templates.Workspace(ws).Render(r.Context(), w); err != nil {
			log.Printf("render workspace error: %v", err)
		}
		return
	}

	pageProps := templates.PageProps{
		Makes:      makes,
		ActiveMake: activeMake,
		Workspace:  ws,
	}
	if err := templates.Page(pageProps).Render(r.Context(), w); err != nil {
		log.Printf("render page error: %v", err)
	}
}
