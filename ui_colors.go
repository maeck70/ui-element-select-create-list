package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"

	"select-create-list/components/selectcreatelist"
	"select-create-list/internal/store"
)

func (a *app) registerColorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /makes/{make}/models/{model}/colors", a.handleAddColor)
	mux.HandleFunc("POST /makes/{make}/models/{model}/colors/select", a.handleSelectColor)
	mux.HandleFunc("DELETE /makes/{make}/models/{model}/colors", a.handleRemoveColor)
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
