package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"select-create-list/components/selectcreatelist"
	"select-create-list/internal/store"
	"select-create-list/templates"
)

func (a *app) registerModelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /makes/{make}/models", a.handleAddModel)
	mux.HandleFunc("POST /makes/{make}/models/select", a.handleSelectModel)
	mux.HandleFunc("DELETE /makes/{make}/models", a.handleRemoveModel)
}

func appendActiveModelQuery(base, activeModel string) string {
	if activeModel == "" {
		return base
	}
	return base + "?activeModel=" + url.QueryEscape(activeModel)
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
