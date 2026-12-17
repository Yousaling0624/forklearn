# Project Rules for AI Assistants

1. **Tech Stack**: Go (`net/http`) + `MyGo` (WebView) + `templ` + `HTMX` + `Alpine.js` + Vanilla CSS + SQLite (`modernc.org/sqlite`) + Pi (`--mode rpc`).
2. **No Frontend Build Tools**: Do NOT introduce React, Vue, Tailwind CSS, npm, Vite, or any `node_modules` dependencies.
3. **Hypermedia First**: Return rendered HTML fragments from Go `templ` handlers for HTMX swaps. Use Alpine.js ONLY for local UI toggles (collapse, theme, drawer).
4. **Strict Editorial UI**: Never use `box-shadow`, gradients, glassmorphism, or large border-radius (>6px). Reuse CSS variables defined in `static/css/app.css`.
5. **Pi Safety**: Always launch Pi in `--mode rpc` with read-only tools (`--tools read,grep,find,ls`) scoped strictly to the course's `docs/` directory.
