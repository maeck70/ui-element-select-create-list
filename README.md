# Select / Create List (`SelectCreateList`)

A reusable **Select / Create List** UI element built for Go web applications using [`a-h/templ`](https://templ.guide/) and [HTMX](https://htmx.org/), with **zero custom JavaScript** and full CSS inheritance from standard HTML form controls.

![Select / Create List demo showing BMW models and i4 M50 color codes](docs/screenshot.png)

## What It Does

`SelectCreateList` combines three familiar controls into a single server-driven list manager:

1. **Create input (`<input type="text">` + `+` button)** — Type a new value and press `Enter` or click `+`.
   - If the value is brand-new, your backend adds it to both the selected list and the available catalog.
   - If the value already exists in the catalog (case-insensitive), it is auto-selected using its canonical casing.
   - If it is already in the selected list, an inline `<output>` notice can be displayed without duplicating it.
2. **Existing-items dropdown (`<select>`)** — Lists only items from the catalog that are **not** yet in the selected list. Picking an item immediately posts to your endpoint via HTMX and moves it into the list. Automatically disables when all catalog items are selected.
3. **Selected items list** — Displays selected items sorted alphabetically, each with a remove (`×`) button that sends an HTMX `DELETE` request and returns the item to the dropdown. Optionally supports clickable/active rows for master-detail views (as shown above, where clicking `i4 M50` opens a second `SelectCreateList` for make-specific color codes).

---

## Using the Component in Your Go + Templ App

The reusable component lives in [`components/selectcreatelist`](components/selectcreatelist/).

### 1. Serve the Component Stylesheet

`selectcreatelist.Handler()` serves the embedded `selectcreatelist.css` via `embed.FS`. Mount it on your router alongside HTMX:

```go
mux.Handle(
	"GET /static/selectcreatelist/",
	http.StripPrefix("/static/selectcreatelist/", selectcreatelist.Handler()),
)
```

Include HTMX and the stylesheet in your `<head>`:

```html
<link rel="stylesheet" href="/static/app.css"/>
<link rel="stylesheet" href="/static/selectcreatelist/selectcreatelist.css"/>
<script src="/static/htmx.min.js" defer></script>
```

### 2. Render `SelectCreateList` in a Templ Template

```go
@selectcreatelist.SelectCreateList(selectcreatelist.Props{
	ID:                    "car-models-widget",
	Selected:              selectedModels,
	Available:             availableModels,
	AddURL:                "/makes/BMW/models",
	SelectURL:             "/makes/BMW/models/select",
	RemoveURL:             "/makes/BMW/models",
	CreatePlaceholder:     "Add new BMW model...",
	SelectPlaceholder:     "Select BMW model...",
	EmptyListMessage:      "No BMW models selected",
	EmptyAvailableMessage: "All models selected",
	Notice:                notice,
})
```

### 3. Implement the HTMX Endpoints

Each action targets `closest [data-scl-root]` with `hx-swap="outerHTML"`, so multiple `SelectCreateList` instances can live on the same page without ID collisions. Each handler updates your backing store and re-renders `selectcreatelist.SelectCreateList(props)`:

| Action | Method & URL | Parameter | Expected Response |
| --- | --- | --- | --- |
| Add / create item | `POST AddURL` | Form field `FieldName` (default `value`) | Re-rendered `SelectCreateList` HTML fragment |
| Select existing item | `POST SelectURL` | Form field `FieldName` (default `value`) | Re-rendered `SelectCreateList` HTML fragment |
| Remove selected item | `DELETE RemoveURL` | Query/form `FieldName` (default `value`) | Re-rendered `SelectCreateList` HTML fragment |

### 4. Props Reference

```go
type Props struct {
	ID                    string // Element ID (default: "select-create-list")
	Selected              []string
	Available             []string
	AddURL                string // POST endpoint for the top "+" form
	SelectURL             string // POST endpoint triggered on <select> change
	RemoveURL             string // DELETE endpoint triggered by row "×" buttons
	CreatePlaceholder     string // Default: "Add new item..."
	SelectPlaceholder     string // Default: "Select an item..."
	EmptyListMessage      string // Default: "No items selected"
	EmptyAvailableMessage string // Default: "All items selected"
	Notice                string // Optional inline status message (<output>)
	FieldName             string // Parameter name sent to endpoints (default: "value")

	// Optional master-detail row selection:
	ActiveItem      string               // Highlights the currently active item
	ItemClickURL    func(item string) string // Makes each row label a clickable HTMX button
	ItemClickTarget string               // HTMX hx-target for row clicks (e.g. "#models-workspace")
	ItemClickSwap   string               // HTMX hx-swap for row clicks (default: "outerHTML")
	ItemClickPush   bool                 // Whether row clicks push URL to browser history
}
```

### 5. Styling & CSS Inheritance

`selectcreatelist.css` wraps its layout rules in `:where(...)` (zero specificity) and uses native HTML form elements (`<input type="text">`, `<button>`, `<select>`) with `font: inherit`, `color: inherit`, and standard CSS system colors (`Field`, `FieldText`, `ButtonBorder`, `GrayText`, `AccentColor`).

- Any CSS you already define for `input`, `select`, and `button` automatically applies to the component.
- To match the selected-items listbox box border/background/radius to custom host tokens, optionally set these CSS custom properties:

```css
:root {
  --scl-field-bg: #ffffff;
  --scl-field-color: #111111;
  --scl-field-border: 1px solid #c4c4c4;
  --scl-field-radius: 3px;
}
```

---

## Demo Application

This repository includes a complete offline-ready demo managing car models and make-specific OEM paint color codes for **BMW**, **Ford**, and **Toyota**:

- Select a **Car Make** at the top of the page.
- Add or pick car models in the left `SelectCreateList`.
- Click any selected model to open a second `SelectCreateList` to the right for that model's valid make-specific color codes (color codes do not cross over between makes).
- Changes auto-save atomically to JSON files in `data/`:
  - `data/catalog.json` — available car models per make
  - `data/selected.json` — selected car models per make
  - `data/colors.json` — make-specific OEM color codes catalog
  - `data/selected_colors.json` — selected color codes per make and model

### Running Locally

```bash
go run .
```

Then open <http://localhost:8080>.

If you modify `.templ` files, regenerate Go templates with:

```bash
templ generate
```

Optional environment variables:
- `PORT` (default `8080`)
- `DATA_DIR` (default `data`)

### Running Tests

```bash
go test -v -race ./...
```

## License

[MIT](LICENSE)
