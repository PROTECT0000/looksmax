# Looksmax: conventions

AI self-improvement app (face analysis, skincare, hair, nutrition + Food Lens, workouts, AI coach).
Plan: see README / the approved plan. Stack: Go (chi, pgx, goose) · SvelteKit 3 SPA (Svelte 5 runes, Tailwind v4) · Postgres 17 + pgvector · RustFS (S3) · Prometheus + Grafana.

## Hard rules
- **All source code, comments, prompts, seed data and commit messages are English.** Only UI strings are bilingual, via `frontend/src/lib/i18n/{en,id}.ts` (add every key to both).
- **Every per-user query runs inside `db.WithUserTx(ctx, userID, fn)`** (RLS). Never query user tables from a system tx. Cross-user work only through the SECURITY DEFINER functions in `backend/internal/db/migrations/00002_rls.sql`.
- New tables owned by a user: add `user_id`, then `ENABLE` + `FORCE ROW LEVEL SECURITY` + an owner policy, in a new migration.
- Calories/macros/loads are computed deterministically in Go, never by the LLM.
- LLM calls go through `llm.Client` (provider-neutral). Set `Request.Task`. No `temperature`, no forced `tool_choice`.
- Prompts are versioned templates: `backend/internal/ai/prompts/<name>/v<N>.tmpl`, include `{{template "safety" .}}` and write output in `{{language .Locale}}`.

## Backend layout
`cmd/api` (serve, migrate) · `cmd/seed` · `cmd/eval` · `internal/<module>/{handler,service,repo}.go`.
Each module exposes `func (h *Handler) Routes(r chi.Router)` (mounted under `/api`, behind auth) and, if it has agent tools, `func Tools(deps) []agent.Tool`.
HTTP helpers: `httpx.Handler`, `httpx.Decode`, `httpx.JSON`, `httpx.UserID(ctx)`, `httpx.Locale(ctx)`, errors via `httpx.NewError`/`httpx.Validation`.
Metrics are all declared in `internal/metrics` (add new ones there). Analytics events: `analytics.Tracker`.

## Frontend layout
Mobile-only app shell (max 430px) except the landing page `(marketing)`. Imports use `#lib/...` with explicit `.js` for TS modules (`#lib/api/client.js`, rune modules `#lib/x/y.svelte.js`).
Design tokens in `src/app.css` (`bg-bg`, `bg-surface`, `bg-surface-2`, `text-muted`, data colors `text-energy|trend|data|protein|fat|carbs`). Numbers use the `num` class (tabular).

## Running
`make up && make migrate && make seed && make dev` → web http://localhost:5174, API :8090, metrics :9464, Grafana http://localhost:3001 (admin/admin), Prometheus :9091, RustFS console :9101.
If `go` fails with a GOROOT error, your shell exports a stale GOROOT: use `env -u GOROOT go ...` (the Makefile does).
