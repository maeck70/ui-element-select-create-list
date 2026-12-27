# Select / Create List (Go + Templ + HTMX)

A lightweight Go web application demonstrating a reusable **Select / Create List** UI component built with [`a-h/templ`](https://templ.guide/) and [HTMX](https://htmx.org/), including a master-detail workflow for car models and make-specific color codes.

## Features

- **Reusable `SelectCreateList` component** (`components/selectcreatelist/`):
  - **Standard HTML form controls**: Uses native `<input type="text">`, `<button type="submit">`, and `<select>` with zero-specificity `:where(...)` structural CSS so it inherits standard HTML/CSS form styling directly from the host page.
  - **Zero custom JavaScript**: Powered purely by standard HTML controls and HTMX.
  - **Add new input (`+`)**: Type a new item and press `Enter` or click `+`. Case-insensitively matches existing catalog items (auto-selecting canonical casing), shows an inline notice if already selected, or creates a new item in both the selected list and catalog.
  - **Select dropdown**: Native `<select>` listing only unselected items alphabetically (disabled when all items are selected).
  - **Selected list**: Alphabetically sorted list matching standard form-field styling, with a remove (`×`) button on each row and optional clickable active-item selection (`ItemClickURL`, `ActiveItem`).
  - **Embedded assets**: Component CSS is embedded via `embed.FS` and served via `selectcreatelist.Handler()`.
- **Master-detail color codes panel**:
  - Click any model in the selected models list to open a second `SelectCreateList` panel to the right for that make/model's valid color codes.
  - Color codes are strictly make-specific and do not cross over between BMW, Ford, and Toyota.
- **Offline-ready**: HTMX (`static/htmx.min.js`) and CSS are vendored locally.
- **JSON persistence**:
  - `data/catalog.json` — available car models per make (updated when new models are created).
  - `data/selected.json` — auto-saved selected car models per make.
  - `data/colors.json` — valid OEM color codes catalog per make (updated when new color codes are created for that make).
  - `data/selected_colors.json` — auto-saved selected color codes per make and model.

## Running

```bash
templ generate
go run .
```

Open <http://localhost:8080>.

Optional environment variables:
- `PORT` (default `8080`)
- `DATA_DIR` (default `data`)

## Testing

```bash
go test -v -race ./...
```
