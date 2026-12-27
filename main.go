package main

import (
	"embed"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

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

	s, err := store.New(
		filepath.Join(dataDir, "catalog.json"),
		filepath.Join(dataDir, "selected.json"),
		filepath.Join(dataDir, "colors.json"),
		filepath.Join(dataDir, "selected_colors.json"),
	)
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

	mux.HandleFunc("POST /makes/{make}/models", a.handleAddModel)
	mux.HandleFunc("POST /makes/{make}/models/select", a.handleSelectModel)
	mux.HandleFunc("DELETE /makes/{make}/models", a.handleRemoveModel)

	mux.HandleFunc("POST /makes/{make}/models/{model}/colors", a.handleAddColor)
	mux.HandleFunc("POST /makes/{make}/models/{model}/colors/select", a.handleSelectColor)
	mux.HandleFunc("DELETE /makes/{make}/models/{model}/colors", a.handleRemoveColor)

	mux.Handle("GET /static/selectcreatelist/", http.StripPrefix("/static/selectcreatelist/", selectcreatelist.Handler()))
	mux.Handle("GET /static/", http.FileServer(http.FS(staticFS)))
	return mux
}

func appendActiveModelQuery(base, activeModel string) string {
	if activeModel == "" {
		return base
	}
	return base + "?activeModel=" + url.QueryEscape(activeModel)
}

func (a *app) modelWidgetProps(makeName, activeModel, notice string) (selectcreatelist.Props, error) {
	selected, available, err := a.store.State(makeName)
	if err != nil {
		return selectcreatelist.Props{}, err
	}
	escapedMake := url.PathEscape(makeName)
	return selectcreatelist.Props{
		ID:                    modelsWidgetID,
		Selected:              selected,
		Available:             available,
		AddURL:                appendActiveModelQuery(fmt.Sprintf("/makes/%s/models", escapedMake), activeModel),
		SelectURL:             appendActiveModelQuery(fmt.Sprintf("/makes/%s/models/select", escapedMake), activeModel),
		RemoveURL:             appendActiveModelQuery(fmt.Sprintf("/makes/%s/models", escapedMake), activeModel),
		CreatePlaceholder:     fmt.Sprintf("Add new %s model...", makeName),
		SelectPlaceholder:     fmt.Sprintf("Select %s model...", makeName),
		EmptyListMessage:      fmt.Sprintf("No %s models selected", makeName),
		EmptyAvailableMessage: "All models selected",
		Notice:                notice,
		ActiveItem:            activeModel,
		ItemClickURL: func(item string) string {
			q := url.Values{}
			q.Set("make", makeName)
			q.Set("model", item)
			return "/?" + q.Encode()
		},
		ItemClickTarget: "#" + workspaceID,
		ItemClickSwap:   "outerHTML",
		ItemClickPush:   true,
	}, nil
}

func (a *app) colorWidgetProps(makeName, modelName, notice string) (selectcreatelist.Props, error) {
	selected, available, err := a.store.ColorState(makeName, modelName)
	if err != nil {
		return selectcreatelist.Props{}, err
	}
	escapedMake := url.PathEscape(makeName)
	escapedModel := url.PathEscape(modelName)
	return selectcreatelist.Props{
		ID:                    colorsWidgetID,
		Selected:              selected,
		Available:             available,
		AddURL:                fmt.Sprintf("/makes/%s/models/%s/colors", escapedMake, escapedModel),
		SelectURL:             fmt.Sprintf("/makes/%s/models/%s/colors/select", escapedMake, escapedModel),
		RemoveURL:             fmt.Sprintf("/makes/%s/models/%s/colors", escapedMake, escapedModel),
		CreatePlaceholder:     fmt.Sprintf("Add new %s color code...", makeName),
		SelectPlaceholder:     fmt.Sprintf("Select %s color code...", makeName),
		EmptyListMessage:      fmt.Sprintf("No color codes selected for %s", modelName),
		EmptyAvailableMessage: "All color codes selected",
		Notice:                notice,
	}, nil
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

func (a *app) resolveActiveModel(makeName string, r *http.Request) string {
	reqActive := r.URL.Query().Get("activeModel")
	if reqActive == "" {
		return ""
	}
	if canonical, ok := a.store.FindSelectedModel(makeName, reqActive); ok {
		return canonical
	}
	return ""
}

func (a *app) handleAddModel(w http.ResponseWriter, r *http.Request) {
	makeName := r.PathValue("make")
	value := r.FormValue("value")

	res, err := a.store.Add(makeName, value)
	if err != nil {
		if errors.Is(err, store.ErrUnknownMake) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	notice := ""
	if res.Status == store.AddStatusAlreadySelected {
		notice = fmt.Sprintf("%q is already in the list", res.Canonical)
	}

	activeModel := a.resolveActiveModel(makeName, r)
	a.renderModelWidget(w, r, makeName, activeModel, notice, false)
}

func (a *app) handleSelectModel(w http.ResponseWriter, r *http.Request) {
	makeName := r.PathValue("make")
	value := r.FormValue("value")

	if err := a.store.Select(makeName, value); err != nil {
		if errors.Is(err, store.ErrUnknownMake) || errors.Is(err, store.ErrUnknownModel) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	activeModel := a.resolveActiveModel(makeName, r)
	a.renderModelWidget(w, r, makeName, activeModel, "", false)
}

func (a *app) handleRemoveModel(w http.ResponseWriter, r *http.Request) {
	makeName := r.PathValue("make")
	value := r.FormValue("value")
	prevActive := r.URL.Query().Get("activeModel")

	if err := a.store.Remove(makeName, value); err != nil {
		if errors.Is(err, store.ErrUnknownMake) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	closeColorPanel := prevActive != "" && strings.EqualFold(prevActive, strings.TrimSpace(value))
	activeModel := ""
	if !closeColorPanel {
		activeModel = a.resolveActiveModel(makeName, r)
	}
	a.renderModelWidget(w, r, makeName, activeModel, "", closeColorPanel)
}

func (a *app) handleAddColor(w http.ResponseWriter, r *http.Request) {
	makeName := r.PathValue("make")
	modelName := r.PathValue("model")
	value := r.FormValue("value")

	res, err := a.store.AddColor(makeName, modelName, value)
	if err != nil {
		if errors.Is(err, store.ErrUnknownMake) || errors.Is(err, store.ErrUnknownModel) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	notice := ""
	if res.Status == store.AddStatusAlreadySelected {
		notice = fmt.Sprintf("%q is already in the list", res.Canonical)
	}

	a.renderColorWidget(w, r, makeName, modelName, notice)
}

func (a *app) handleSelectColor(w http.ResponseWriter, r *http.Request) {
	makeName := r.PathValue("make")
	modelName := r.PathValue("model")
	value := r.FormValue("value")

	if err := a.store.SelectColor(makeName, modelName, value); err != nil {
		if errors.Is(err, store.ErrUnknownMake) || errors.Is(err, store.ErrUnknownModel) || errors.Is(err, store.ErrUnknownColor) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	a.renderColorWidget(w, r, makeName, modelName, "")
}

func (a *app) handleRemoveColor(w http.ResponseWriter, r *http.Request) {
	makeName := r.PathValue("make")
	modelName := r.PathValue("model")
	value := r.FormValue("value")

	if err := a.store.RemoveColor(makeName, modelName, value); err != nil {
		if errors.Is(err, store.ErrUnknownMake) || errors.Is(err, store.ErrUnknownModel) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	a.renderColorWidget(w, r, makeName, modelName, "")
}

func (a *app) renderModelWidget(w http.ResponseWriter, r *http.Request, makeName, activeModel, notice string, closeColorPanel bool) {
	widget, err := a.modelWidgetProps(makeName, activeModel, notice)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if closeColorPanel {
		w.Header().Set("HX-Push-Url", "/?make="+url.QueryEscape(makeName))
	}
	if err := selectcreatelist.SelectCreateList(widget).Render(r.Context(), w); err != nil {
		log.Printf("render model widget error: %v", err)
		return
	}
	if closeColorPanel {
		if err := templates.CloseColorPanelOOB().Render(r.Context(), w); err != nil {
			log.Printf("render close color panel oob error: %v", err)
		}
	}
}

func (a *app) renderColorWidget(w http.ResponseWriter, r *http.Request, makeName, modelName, notice string) {
	widget, err := a.colorWidgetProps(makeName, modelName, notice)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := selectcreatelist.SelectCreateList(widget).Render(r.Context(), w); err != nil {
		log.Printf("render color widget error: %v", err)
	}
}
