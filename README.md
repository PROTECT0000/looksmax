# Looksmax

**An AI self-improvement coach for the face, skin, hair, nutrition and training.**
Users upload a front and side photo, answer a short onboarding, and get a face analysis, a daily plan, a skincare routine, hairstyle suggestions, calorie targets with photo-based food logging, a training program, and a coach they can chat with. The coach searches the user's own history with vector search and changes their plan only after they approve.

Live: **https://<your-domain>** · Mobile-first web app (installable PWA), UI in Indonesian and English.

<p align="center">
  <img src="docs/screenshots/landing.png" width="220" alt="Landing page">
  <img src="docs/screenshots/today.png" width="220" alt="Today: daily checklist, streak and XP">
  <img src="docs/screenshots/analysis.png" width="220" alt="Face analysis with overlay">
</p>

---

## Contents

- [Featured screens](#featured-screens)
- [Features](#features)
- [Tech stack](#tech-stack)
- [Architecture](#architecture)
- [AI harness](#ai-harness)
- [Vector search](#vector-search)
- [Security and row-level security](#security-and-row-level-security)
- [Monitoring and analytics](#monitoring-and-analytics)
- [Infrastructure and deployment](#infrastructure-and-deployment)
- [Running locally](#running-locally)
- [Repository layout](#repository-layout)

## Featured screens

Screenshots are from the production deployment, signed in as a seeded demo account (Indonesian UI).

<table>
  <tr>
    <td align="center"><img src="docs/screenshots/today.png" width="200"><br><b>Today</b><br><sub>Daily checklist, streak, level and XP</sub></td>
    <td align="center"><img src="docs/screenshots/analysis.png" width="200"><br><b>Face analysis</b><br><sub>Proportion lines, landmarks and skin markers over the photo</sub></td>
    <td align="center"><img src="docs/screenshots/hair.png" width="200"><br><b>Hair</b><br><sub>Ranked hairstyles with a try-on preview on the user's own photo</sub></td>
    <td align="center"><img src="docs/screenshots/skin.png" width="200"><br><b>Skincare</b><br><sub>AM/PM routine built from the skin quiz and analysis</sub></td>
  </tr>
  <tr>
    <td align="center"><img src="docs/screenshots/nutrition.png" width="200"><br><b>Nutrition</b><br><sub>Calories, macros and daily sugar/sodium limits</sub></td>
    <td align="center"><img src="docs/screenshots/train.png" width="200"><br><b>Training</b><br><sub>Weekly program with sets, reps and RPE</sub></td>
    <td align="center"><img src="docs/screenshots/coach.png" width="200"><br><b>AI coach</b><br><sub>Chat with tool calls; a Food Lens result logged from a photo</sub></td>
    <td align="center"><img src="docs/screenshots/progress.png" width="200"><br><b>Progress</b><br><sub>Photo comparison, weight, body fat and waist trends</sub></td>
  </tr>
  <tr>
    <td align="center"><img src="docs/screenshots/search.png" width="200"><br><b>Personal search</b><br><sub>Semantic search over the user's own logs, notes and chats</sub></td>
    <td align="center"><img src="docs/screenshots/notes.png" width="200"><br><b>Notes</b><br><sub>Private notes protected by row-level security</sub></td>
    <td align="center"><img src="docs/screenshots/me.png" width="200"><br><b>Me</b><br><sub>Latest scores and entry points to every module</sub></td>
    <td align="center"><img src="docs/screenshots/landing.png" width="200"><br><b>Landing</b><br><sub>Public page with the Food Lens preview</sub></td>
  </tr>
</table>

## Features

| Area | What it does |
|---|---|
| **Onboarding** | Eight resumable steps: language and consent (18+), body data, goals and budget, a skin quiz scored in Go, hair profile, lifestyle and diet, then front/side/45° photos. A background job then builds the baseline report. |
| **Face analysis** | A multi-step vision pipeline: quality gate (rejects unusable photos with guidance), objective observations, rubric scoring with recommendations, and a Go validator with one repair pass. Results are drawn as an interactive overlay (facial thirds, landmarks, skin markers) and can be compared over time. |
| **Daily plan** | Morning, evening and anytime tasks generated from the analysis and goals, with streaks, XP and levels. Workout sessions are synced into the plan automatically. |
| **Skincare** | AM/PM routine builder, deterministic ingredient-conflict checker, product label scanner, dupe finder by vector similarity, skin log. Prescription-only actives are flagged and never added automatically. |
| **Hair** | Recommendations from a 41-style library (vector search + model ranking), care routine, barber instructions, and an image-model try-on on the user's own front photo. |
| **Nutrition** | TDEE and macro targets computed in Go (Mifflin-St Jeor, max 25% deficit, calorie floors). **Food Lens**: photograph a meal, every item gets a box on the photo with grams, kcal and macros; edit portions or draw a missing item, then save to the log. Text logging ("2 tusuk sate + lontong") matched to a 245-item Indonesian food catalog. Weekly meal plans. |
| **Training** | Program builder from goal, level, days and equipment, with safe volume checks; a 96-exercise library with semantic search and swaps; an active-session logger with rest timer; deterministic progressive overload and automatic PRs. |
| **Progress** | Periodic photos with a compare view, re-analysis with score deltas, weight and measurement trends. |
| **AI coach** | Streaming chat with tool calling over the user's own data, long-term memory the user can edit, and approval cards for any change to the plan, routine or program. A risk classifier runs before each turn. |
| **Personal search and notes** | Hybrid semantic search across food, skin and workout logs, notes and chat; a simple private notebook. |

Safety rules are built into every prompt: no bone smashing, steroids/SARMs, DIY injections, crash diets or diet pills, medical topics are referred to professionals, and the app is for adults only.

## Tech stack

| Layer | Technology |
|---|---|
| Frontend | SvelteKit (Svelte 5 runes) as a single-page app, TypeScript, Tailwind CSS v4, custom SVG charts (d3-scale/d3-shape), PWA manifest |
| Backend | Go, chi router, pgx, goose migrations, structured logging with slog |
| Database | PostgreSQL 17 with **pgvector** (HNSW indexes), `pg_trgm` and full-text search, **row-level security** on every user table |
| Object storage | RustFS (S3-compatible); private bucket, presigned URLs, EXIF/GPS stripped on upload |
| AI models | Claude Opus 5.5 via the Anthropic API (coach, vision, plans; provider-neutral client also speaks OpenAI-compatible APIs) · `qwen/qwen3-embedding-8b` (1024 dimensions) via OpenRouter · `google/gemini-3.1-flash-image` via OpenRouter for the hair try-on |
| Auth | Email + password hashed with argon2id, short-lived JWT access token, rotating refresh token in an HTTP-only cookie |
| Observability | Prometheus, Grafana (four provisioned dashboards), node exporter, postgres exporter |
| Infrastructure | AWS EC2 t4g.micro (Arm, Jakarta) with an Elastic IP, Docker Compose, Caddy with automatic HTTPS, Cloudflare DNS |

## Architecture

```mermaid
flowchart LR
  B["Browser<br/>SvelteKit SPA"] -- HTTPS --> C["Caddy<br/>TLS + reverse proxy"]
  subgraph VM["AWS EC2 t4g.micro (Jakarta) · Docker Compose"]
    C --> A["Go API (chi)<br/>auth · modules · jobs · agent"]
    C -- "/grafana" --> G[Grafana]
    C -- "s3 subdomain (GET only)" --> S[(RustFS<br/>S3 photos)]
    A --> P[("PostgreSQL 17<br/>pgvector · RLS")]
    A --> S
    PR[Prometheus] -- scrape /metrics --> A
    PR --> NE[node exporter]
    PR --> PE[postgres exporter]
    G --> PR
    G -- analytics views --> P
  end
  A -- HTTPS --> L["Anthropic API<br/>Claude Opus 5.5"]
  A -- HTTPS --> O["OpenRouter<br/>embeddings · image model"]
```

- The Go binary embeds the compiled SPA and serves it next to the JSON API under `/api`.
- Long AI work (analysis, plans, routines, programs, try-on) runs as **jobs** in a Postgres-backed queue; the client polls `GET /api/jobs/{id}` and shows progress stages.
- Every module follows `internal/<module>/{handler,service,repo}.go` and exposes `Routes(r chi.Router)` plus its agent tools.

## AI harness

The agent loop is self-hosted so it stays provider-neutral and every tool can use the database under row-level security.

- **Provider layer** (`internal/llm`): one message model for text, images, tool use and provider-specific blocks; adapters for the Anthropic Messages API and OpenAI-compatible APIs; streaming; structured output validated against Go structs with one repair retry; per-task model routing; retries, timeouts, a circuit breaker and daily per-user quotas.
- **Agent runtime** (`internal/agent`): tools declare a JSON schema generated from Go structs, a kind (read / compute / write) and an approval policy. Read and compute tools run in parallel, writes run in order. Loops are bounded by steps, tokens, wall-clock time and repeated-call detection.
- **Human in the loop**: write tools such as `propose_plan_change`, `propose_routine_change` and `propose_workout_change` only create a pending action; the user approves it on a card and Go applies it. Low-risk writes (`log_food`, `save_memory`, `log_workout_set`) apply immediately with undo.
- **Coach tools** include `get_profile`, `get_today_tasks`, `get_recent_logs`, `search_my_history`, `recall_memories`, `search_foods`, `search_hairstyles`, `search_products`, `find_product_dupes`, `search_exercises`, `find_exercise_alternatives`, `suggest_next_loads`, `compute_nutrition_targets`, `check_ingredient_conflicts` and `analyze_food_photo`.
- **Numbers are deterministic**: calories, macros, training loads and skin-quiz scores are computed in Go, never by the model.
- **Prompts** are versioned templates in `backend/internal/ai/prompts/<name>/v<N>.tmpl`, share a safety partial and take the output language as a parameter.
- **Onboarding speed**: the baseline job runs its steps concurrently and asks for fast output at low effort (`llm.Tuning`), falling back to standard speed on rate limits. A full baseline takes about one minute.
- **Tracing**: every run and step is stored (`agent_runs`, `agent_steps`) with model, prompt version, tokens, cost and latency, and exported as Prometheus metrics.

## Vector search

All embeddings live in the same PostgreSQL database as the rows they describe.

| Corpus | Size | Used by |
|---|---|---|
| Foods | 245 Indonesian and common foods | text logging, Food Lens matching, coach |
| Hairstyles | 41 styles | hair recommendations |
| Exercises | 96 exercises | program builder, exercise swap |
| Skincare products | 66 products (+ user scans) | routine builder, dupe finder |
| User documents | logs, notes, analyses, chat | personal search, coach `search_my_history` |
| User memories | coach memory | recall ranked by similarity, recency and importance |

Each row is turned into a fixed text and embedded with `qwen/qwen3-embedding-8b` at 1024 dimensions into a `vector(1024)` column with an HNSW cosine index. A query runs three rankers in one SQL statement (vector similarity, full-text rank and trigram similarity) and merges them with **reciprocal rank fusion** (k = 60). A background job embeds new or changed rows every 10 minutes, and notes are embedded right after saving. Without an embedding key, search falls back to the two lexical rankers.

## Security and row-level security

- The API connects as `looksmax_app`, a role **without** `BYPASSRLS`. Migrations run as a separate owner role; Grafana reads only aggregated views as a read-only analytics role.
- Every request that touches user data runs inside `db.WithUserTx`, which sets `app.user_id` for that transaction. Every user-owned table has `ENABLE` and `FORCE ROW LEVEL SECURITY` with owner-only policies, so a query that forgets a `user_id` filter still cannot see another user's rows. Cross-user work goes only through a few narrow `SECURITY DEFINER` functions.
- `scripts/rls-proof.sh <base-url> [ssh-host]` demonstrates it with two accounts: A can read and edit its note, B gets 404 on A's note through the API, and the same statements in SQL as B affect 0 rows. An integration test checks that all user tables have forced RLS and that cross-user reads, writes and inserts fail.
- API keys and secrets exist only in `.env` files on the server (mode 600); they are never committed or sent to the browser.
- Photos are re-encoded on upload (metadata and GPS removed) and served through short-lived presigned URLs. Deleting the account deletes all rows and objects.

## Monitoring and analytics

Prometheus scrapes the API, the host and PostgreSQL; Grafana is served at `/grafana` with four provisioned dashboards (`deploy/grafana/dashboards`):

1. **Backend Overview**: request rate per route (req/s), error rates, p50/p95/p99 response time (s), in-flight requests, process CPU and memory, goroutines, GC, database pool, job queue.
2. **Infrastructure**: host CPU, memory, disk and network; PostgreSQL connections, transactions and cache hit rate.
3. **AI & Agent**: model requests, latency, tokens and cost per task, structured-output repairs, tool calls, steps per run, safety flags, feedback, recent traces.
4. **Product Analytics**: DAU/WAU/MAU, sign-ups, onboarding funnel, retention, feature usage, task completion, AI cost per active user.

HTTP metrics are labelled with the chi route pattern, never the raw path. Product events are stored in `analytics_events` and rolled up into materialized views every 15 minutes. Alert rules cover error rate, p95 latency, model errors, queue backlog and memory.

## Infrastructure and deployment

Production runs on one **AWS EC2 t4g.micro** (2 Arm vCPUs, 1 GiB RAM, 2 GiB swap) in `ap-southeast-3` (Jakarta) with an Elastic IP. Cloudflare DNS points `<your-domain>` and `s3.<your-domain>` at it (DNS only), and Caddy obtains Let's Encrypt certificates.

`deploy/prod/docker-compose.yml` runs Caddy, the API, PostgreSQL, RustFS, Prometheus, Grafana, the node exporter and the postgres exporter, each with a memory limit sized for the small instance.

```sh
deploy/prod/deploy.sh <host-ip>          # build the arm64 image locally, ship it, migrate, seed catalogs, restart
deploy/prod/deploy.sh <host-ip> --demo   # also recreate the demo accounts and analyze their face photos
```

The server's environment lives in `/opt/looksmax/deploy/prod/.env` (see `deploy/prod/env.example`).

## Running locally

Requirements: Docker, Go, Node.js.

```sh
cp .env.example .env      # set LLM_API_KEY; EMBEDDING_API_KEY and IMAGEGEN_API_KEY are optional
make up                   # Postgres + pgvector, RustFS, Prometheus, Grafana, exporters
make migrate
make seed                 # catalogs (foods, hairstyles, exercises, skincare products)
make seed-demo            # optional: 3 demo accounts with ~60 days of history
make dev                  # API on :8090, web on http://localhost:5174
```

| Service | URL |
|---|---|
| Web app | http://localhost:5174 |
| API | http://localhost:8090 (metrics on :9464) |
| Grafana | http://localhost:3001 (admin / admin) |
| Prometheus | http://localhost:9091 |
| RustFS console | http://localhost:9101 |

`make check` runs `go vet`, the Go tests (including RLS integration tests against the local database) and `svelte-check`. If `go` fails with a GOROOT error, your shell exports a stale `GOROOT`; the Makefile already runs Go with `env -u GOROOT`.

## Repository layout

```
backend/
  cmd/api            server, `migrate` subcommand
  cmd/seed           catalogs and demo accounts
  cmd/eval           scenario-based evaluation of the agents
  internal/
    llm/ agent/ ai/  provider layer, agent runtime, prompts, safety, pipelines
    vectorsearch/    hybrid search and embedding backfill
    db/              connection, WithUserTx, migrations (RLS policies in 00002_rls.sql)
    analysis/ plan/ skincare/ hair/ nutrition/ foodlens/ workout/
    progress/ coach/ memory/ search/ notes/ onboarding/ account/
    metrics/ analytics/ jobs/ storage/ media/ httpx/
  seed/              catalog JSON and demo face photos
frontend/            SvelteKit app (routes: marketing, auth, onboarding, app)
deploy/              Prometheus, Grafana provisioning, production compose, Caddy, deploy scripts
scripts/             rls-proof.sh
docs/                API contract and screenshots
```

## License

[MIT](LICENSE)
