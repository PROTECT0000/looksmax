# Looksmax HTTP API (contract between backend modules and the frontend)

All paths are under `/api`. JSON is snake_case. Auth: `Authorization: Bearer <access_token>` (all endpoints except `/auth/*`).
Errors: `{"error":{"code":"...","message":"...","details":...}}`. Dates `YYYY-MM-DD`, timestamps RFC3339.
Coordinates in overlays are **normalized 0..1** relative to the *analysis image* (`analysis_width` x `analysis_height`).
Long AI work returns `{"job_id": "..."}`; poll `GET /jobs/{id}` until `status` is `succeeded|failed`; the payload is in `result`.

Legend: **[B]** domain backend agent, **[D]** observability/analytics agent, **[A]** AI core (runtime used by [B] handlers), **[W0]** done.

## Common
| Method & path | Body / query | Response |
|---|---|---|
| [W0] POST /auth/register | `{email,password,display_name,locale}` | `TokenResponse {access_token, expires_at, user: User}` + refresh cookie |
| [W0] POST /auth/login, /auth/refresh, /auth/logout | | `TokenResponse` / 204 |
| [W0] GET /me, PATCH /me | `{display_name?, locale?}` | `User {id,email,display_name,locale,onboarding_step,onboarding_completed_at,created_at}` |
| [B] DELETE /me | | 204 (deletes all user data + `users/<id>/` objects) |
| [B] GET /jobs/{id} | | `Job {id, kind, status: queued|running|succeeded|failed, progress: {stage, message, percent}?, result?, error?}` |
| [B] POST /photos | multipart `file` (jpeg/png/webp ≤ 15MB; HEIC → 415 `unsupported_image`, convert on device), `kind` (face_front|face_side|face_45|body|skin|hair|food|product|progress|chat) | `Photo {id, kind, url, width, height, analysis_width, analysis_height, taken_at}` (url = presigned, ~15 min) |
| [B] GET /photos/{id} | | `Photo` (fresh url) |
| [D] POST /events | `{session_id, events:[{name, props?, occurred_at}]}` (names: screen_view, feature_opened, workout_started) | 202 |
| [D] POST /feedback | `{target_kind, target_id, rating: -1|1, comment?}` | 204 |

## Onboarding [B]
`GET /onboarding` → `{step, completed_at, data: {...all saved fields}}`
`PUT /onboarding/steps/{n}` → `{step, data}`; bodies:
1. `{locale, age_confirmed: true, consents: {disclaimer: true, photo_storage: bool}}`
2. `{sex: male|female, birth_date, height_cm, weight_kg, activity_level: sedentary|light|moderate|active|very_active}` (must be 18+)
3. `{focus_areas: [face|skin|hair|body|nutrition], primary_goal, daily_minutes: 10|20|45|60, budget_tier: low|mid|high, fitness?: {level: beginner|intermediate|advanced, days_per_week: 2-6, session_minutes, equipment: [gym|dumbbells|barbell|kettlebell|bands|pullup_bar|bench|none], injuries: [string], parq: {chest_pain, dizziness, heart_condition, joint_problem, blood_pressure_medication, other_reason: bool}}}`
4. `{answers: {shine_midday: 1-4, tightness_after_wash: 1-4, breakouts: 1-4, sensitivity: 1-4, flaking: 1-4, pores: 1-4}, concerns: [acne|dark_spots|texture|redness|dullness|aging|dark_circles|oiliness|dryness]}` → data includes computed `skin.skin_type: oily|dry|combination|normal|sensitive`
5. `{texture: straight|wavy|curly|coily, length: buzz|short|medium|long, density: thin|medium|thick, concerns: [thinning|receding|dandruff|frizz|oily_scalp|dry_scalp]}`
6. `{sleep_hours, water_liters, smoking: bool, diet: {halal: bool, vegetarian: bool, allergies: [string]}}`
7. `{photos: {front: photo_id, side: photo_id, angle45?: photo_id}}`
`POST /onboarding/complete` → `{job_id}` (kind `baseline`); progress stages: `analyzing_face`, `computing_targets`, `building_plan`, `hair`, `skincare`, `workout`, `done`. Result `{analysis_id, plan_id}`.

## Face analysis [B]
`POST /analyses {kind: "face", photo_ids: [...]}` → `{job_id}` (result `{analysis_id}`; status `rejected` with `result.reason` when photos unusable)
`GET /analyses?kind=face` → `[{id, kind, status, created_at, scores}]`
`GET /analyses/{id}` → `Analysis`:
```
{ id, kind, status, created_at,
  photos: [{id, kind, url, analysis_width, analysis_height}],
  scores: {overall, potential, skin, jawline, hair, grooming, facial_leanness, symmetry},   // 1-10, one decimal
  result: { face_shape, summary, photo_quality: {ok, issues: []},
            strengths: [{title, detail}],
            improvements: [{area, title, detail, kind: softmax|professional, priority: 1|2|3, timeframe}],
            quick_wins: [string], thirds: {upper, middle, lower}   // ratios summing to ~1
          },
  annotations: { "<photo_id>": [Annotation] } }   // thirds lines (category "thirds"), landmarks ("landmark"), skin markers ("acne"|"pigmentation"|"under_eye"|"redness"), each payload {title, detail}
```
`GET /analyses/compare?a=&b=` → `{a: Analysis, b: Analysis, delta: {overall, skin, ...}}`

## Plan, tasks, dashboard [B]
`GET /plans/active` → `{id, starts_on, ends_on, summary: {headline, focus: [string], notes}, tasks: [Task]}` (404 if none)
`POST /plans/regenerate` → `{job_id}`
`GET /tasks/today?date=` → `{date, tasks: [Task & {completed: bool}], streak, xp, level, level_progress: 0..1}`
`Task {id, module: skin|hair|nutrition|workout|face|lifestyle|grooming, title, description, slot: am|pm|anytime, xp}`
`POST /tasks/{id}/complete {date}` → `{xp, level, level_progress, streak}`; `DELETE /tasks/{id}/complete?date=` → same
`GET /dashboard` → `{layout: [InsightKey], insights: {...}}`; `PUT /dashboard/layout {layout}`
InsightKey ∈ `tasks, calories, macros, weight_trend, workouts_week, habit_grid, looks_score`:
- `calories {target, consumed, remaining}`; `macros {protein: {target, consumed}, carbs: {...}, fat: {...}}`
- `weight_trend {points: [{date, weight_kg, trend_kg}], change_7d}`; `workouts_week {done, planned, volume_kg}`
- `habit_grid {days: [{date, completed, total}]}` (last 35 days); `looks_score {points: [{date, overall}], latest, potential}`

## Skincare [B]
`GET /skincare/routine` → `{skin_type, concerns, am: [Step], pm: [Step]}`; `Step {order, category, name, product_id?, instructions, frequency: daily|2-3x_week|weekly}`
`PUT /skincare/routine/{am|pm} {steps}`; `POST /skincare/routine/generate` → `{job_id}`
`POST /skincare/check-conflicts {ingredients?: [string], product_ids?: [uuid]}` → `{conflicts: [{a, b, severity: high|medium|low, reason, advice}]}`
`POST /skincare/products/scan {photo_id}` → `{job_id}`, result `ProductScan`:
`{product: Product, fit: {score: 1-10, summary, good: [string], watch: [string]}, conflicts: [...], photo: Photo, annotations: [Annotation]}` (ingredient line boxes; category `ok|watch|conflict`, payload `{ingredient, note}`)
`GET /skincare/products?q=&category=&max_price_tier=&rx=only|exclude` → `[Product]` (`Product.rx` = prescription-only / obat keras); `GET /skincare/products/{id}/dupes` → `[Product & {similarity}]`
`Product {id, name, brand, category, price_tier, ingredients, actives, description}`
`GET /skincare/logs` → `[{id, logged_on, condition, notes, photo?: Photo, annotations?}]`; `POST /skincare/logs {photo_id?, condition: 1-5, notes}`

## Hair [B]
`GET /hair/recommendations` → `{id, created_at, styles: [{hairstyle: Hairstyle, why, fit_score: 1-10, barber_card: {summary, top, sides, back, fade, clipper_guard, finish, ask_for}, styling}], routine: [{title, detail, frequency}], hairline_note?}` (404 if none)
`POST /hair/recommendations` → `{job_id}`
`GET /hair/styles?q=&texture=&face_shape=` → `[Hairstyle {id, slug, name, description, face_shapes, hair_textures, lengths, maintenance, tags}]`; `GET /hair/styles/{id}/similar`
`POST /hair/styles/{id}/preview {photo_id?}` → 202 `{job_id}`; try-on: the user's front photo (given `photo_id`, kind `face_front|progress`, else the latest one) edited to wear the style. 422 `no_face_photo`, 429 `preview_quota` (10 model previews per user per UTC day; placeholder previews are free). Job result `{preview: HairPreview}`
`GET /hair/previews?style_id=` → `{provider: "openrouter"|"placeholder", previews: [HairPreview {id, hairstyle_id, photo: Photo (kind hair_preview), source_photo: Photo?, provider, created_at}]}` (latest per style). Provider is `placeholder` (grayscale copy, no API call) until `IMAGEGEN_API_KEY` is set.

## Nutrition [B]
`GET /nutrition/targets` → `Targets {goal, bmr, tdee, calories, protein_g, carbs_g, fat_g, fiber_g, sugar_limit_g, sodium_limit_mg}` (`sugar_limit_g` = 50, `sodium_limit_mg` = 2000: fixed WHO daily upper limits, not goals; ideal free sugar < 25 g); `POST /nutrition/targets/recompute {goal?}` → `Targets`
`GET /nutrition/day?date=` → `{date, targets, totals: Macros, remaining: Macros, logs: [FoodLog]}` (`targets` includes `sugar_limit_g`/`sodium_limit_mg`; `remaining.sugar_g`/`remaining.sodium_mg` = limit − consumed, negative when over)
`Macros {kcal, protein_g, carbs_g, fat_g, fiber_g, sugar_g, sodium_mg}` (`sugar_g` in g, `sodium_mg` in mg; both `null` when unknown, e.g. items logged before they were tracked; sums skip unknown items and an empty sum is 0); `FoodLog {id, meal, logged_at, source, photo?: Photo, note, totals: Macros, items: [{id, name, grams, kcal, protein_g, carbs_g, fat_g, fiber_g, sugar_g, sodium_mg, estimated, box?}]}`
`GET /nutrition/history?days=30` → `{days: [{date} & Macros], average_kcal, weight: [{date, weight_kg, trend_kg}]}`
`POST /nutrition/logs/text {text, meal, date?}` → `FoodLog`; `POST /nutrition/logs {meal, date?, items: [{food_id?, name, grams}]}` → `FoodLog`; `DELETE /nutrition/logs/{id}`
`GET /foods/search?q=` → `[Food {id, name, local_name, category, kcal_per_100g, protein_per_100g, carbs_per_100g, fat_per_100g, fiber_per_100g, sugar_per_100g, sodium_mg_per_100g, default_serving_g, serving_label}]` (sugar/sodium `null` when unknown)
`GET /nutrition/meal-plan` → `MealPlan {id, week_start, days: [{date, meals: [{meal, name, description, items: [{name, grams}], kcal, protein_g, carbs_g, fat_g}]}], tips: [string]}` (404 if none); `POST /nutrition/meal-plan` → `{job_id}`

### Food Lens [B]
`POST /foodlens/scans {photo_id}` → **SSE**: `event: progress {stage: detecting|matching|done, message}`, `event: done {scan: FoodScan}`, `event: error {code, message}`
```
FoodScan { id, status: ready|rejected|failed|logged, message?,
  photo: {id, url, analysis_width, analysis_height},
  items: [FoodLensItem], totals: Macros,
  day: {target_kcal, consumed_kcal, remaining_kcal} }   // consumed = already logged today; remaining = target − consumed − this scan
FoodLensItem { id, name, local_name?, box: [x1,y1,x2,y2], grams, household?, cooking?, hidden_calories: [string],
  confidence, food_id?, match_similarity?, estimated: bool, nutrition: Macros, per_100g: Macros }
```
`POST /foodlens/scans/{id}/recalc {items: [{id, name, grams, food_id?, box, removed?: bool}]}` → `FoodScan` (deterministic; rename = re-match by vector search, no LLM)
`POST /foodlens/scans/{id}/items {box}` → `FoodLensItem` (crops the region and detects one item)
`POST /foodlens/scans/{id}/log {meal, date?, items: [...same as recalc], portion?}` (portion = share eaten, default 1, scales logged grams and nutrition) → `FoodLog`

## Workout [B]
`GET /workout/program` → `Program {id, name, goal, days_per_week, weeks, notes, days: [{id, day_index, name, weekday?, exercises: [{exercise: ExerciseRef, sets, reps_min, reps_max, rpe, rest_seconds, notes}]}]}` (404 if none)
`POST /workout/program/generate {goal?, days_per_week?, equipment?}` → `{job_id}`
`POST /workout/program/days/{day_id}/swap {from_exercise_id, to_exercise_id}` → `Program`
`GET /exercises?q=&equipment=&muscle=` → `[Exercise {id, slug, name, description, category, primary_muscles, secondary_muscles, equipment, level, cues, contraindications}]`
`GET /exercises/{id}/alternatives?equipment=&injury=` → `[Exercise & {similarity}]`
`POST /workout/sessions {program_day_id?}` → `Session`; `GET /workout/sessions/active` → `Session` (404 if none); `GET /workout/sessions/{id}`
`Session {id, started_at, ended_at?, day?: {id, name}, exercises: [{exercise: ExerciseRef, target: {sets, reps_min, reps_max, rpe, rest_seconds}, suggestion: {weight_kg, reps, note}, sets: [Set]}]}`
`Set {id, exercise_id, set_index, reps, weight_kg, rpe?, is_warmup}`
`POST /workout/sessions/{id}/sets {exercise_id, set_index, reps, weight_kg, rpe?, is_warmup?}` → `{set: Set, pr?: {metric, value}}`; `DELETE /workout/sets/{id}`
`POST /workout/sessions/{id}/finish {notes?}` → `{session: Session, summary: {duration_min, volume_kg, sets, prs: [{exercise_name, metric, value}], est_kcal}}`
`GET /workout/history?days=56` → `{sessions: [{id, date, name, volume_kg, sets}], weekly: [{week_start, volume_kg, sessions}]}`
`GET /workout/prs` → `[{exercise: ExerciseRef, metric, value, achieved_at}]`
`ExerciseRef {id, slug, name, primary_muscles, equipment}`

## Progress [B]
`GET /progress/overview` → `{photos: [Photo], analyses: [{id, created_at, scores}], metrics: [{date, weight_kg, trend_kg, body_fat_pct, waist_cm}], strength: [{exercise: ExerciseRef, points: [{date, e1rm}]}]}`
`POST /progress/metrics {date, weight_kg?, body_fat_pct?, waist_cm?, neck_cm?}` → 204
`POST /progress/reanalyze {photo_ids}` → `{job_id}` (result `{analysis_id}`)

## Coach [B handlers on top of the [A] runner]
`GET /coach/conversations` → `[{id, title, updated_at}]`; `POST /coach/conversations` → `{id}`
`GET /coach/conversations/{id}/messages` → `[{id, role: user|assistant, text, photos?: [Photo], displays: [Display], created_at}]`
`POST /coach/conversations/{id}/messages {text, photo_ids?}` → **SSE**, one event per agent event, `event: <type>`, data as below:
- `run_started {run_id}` · `text_delta {text}` · `tool_started {tool_use_id, name, label}` · `tool_finished {tool_use_id, name, status, display?}`
- `action_proposed {action_id, kind, summary, payload}` · `card {kind, data}` (e.g. kind `food_scan` with a FoodScan) · `safety {categories}`
- `message_done {message_id, run_id, status, conversation_id}` · `error {code, message}` (conversation_id differs from the URL id when a long thread was continued in a new conversation; switch to it)
`Display {kind: tool_call|action|card|undo, tool_name?, tool_use_id?, data}`
`POST /coach/actions/{id} {approve: bool}` → `{status, result}`; `POST /coach/undo {kind, target_id}` → 204
Tool names (for UI labels via i18n key `tool.<name>`): see backend `internal/*/tools.go`.

## Memory & search [B]
`GET /memories` → `[{id, kind, content, importance, source, created_at}]`; `PATCH /memories/{id} {content?, importance?}`; `DELETE /memories/{id}`
`GET /search?q=&kinds=food_log,skin_log,workout,note,chat` → `[{kind, source_id, snippet, occurred_at, score}]`

## Backend implementation notes [B]
- Job results: `baseline` → `{analysis_id, plan_id, failed_steps: [string]}` (optional steps that failed are listed, the job still succeeds; `analysis_status: "rejected"` + `analysis_reason` when the front photo was unusable); `face_analysis` / `POST /progress/reanalyze` → `{analysis_id, status: succeeded|rejected, reason?}`; `plan` → `{plan_id}`; `meal_plan` → `{meal_plan_id}`; `hair_recommend` → `{recommendation_id}`; `workout_program` → `{program_id}`; `skincare_routine` → `{am, pm, notes}`; `product_scan` → `ProductScan` or `{status: "rejected", reason}` when the label is unreadable.
- `Task` also includes `schedule: {type: daily|weekly, days?: [1..7]}`. Workout program days appear as weekly `workout` tasks automatically.
- `FoodLog` also includes `logged_on` (date). `POST /nutrition/logs` returns 422 `unknown_food` with `details: [{name, options: [Food]}]` when an item without `food_id` does not match the catalog.
- Food Lens: `GET /foodlens/scans/{id}` returns the `FoodScan`. In `recalc`/`log`, items omitted from `items` stay unchanged; `log` on an already logged scan → 409 `scan_logged`. `POST /foodlens/scans/{id}/items` → 422 `no_food_in_region` when nothing is found.
- `Session.exercises[].suggestion.note` is a code: `first_session | increase_load | add_reps | repeat | deload` (`weight_kg` 0 on `first_session` = choose a weight you can do for the top of the range at RPE ~7). `pr` is only returned when an existing record is beaten.
- `PUT /skincare/routine/{slot}` returns the full routine plus `conflicts` for that slot. `GET /skincare/products` accepts `max_price_tier`, `GET /exercises` accepts `category`, `GET /hair/styles` accepts `length`, `POST /skincare/logs` accepts optional `date`.
- `PUT /onboarding/steps/1` also updates `users.locale` and accepts optional `timezone` (IANA, default Asia/Jakarta). `onboarding_step` is the highest completed step. Step 2 also records today's weight in body metrics. Step 3 requires `fitness` when `body` is a focus area.
- `POST /coach/undo` → 409 `undo_unavailable` when the undo window expired; `POST /coach/actions/{id}` → 404 unknown, 409 already decided.

## Seeding (catalogs and demo accounts)
- `make seed` (`looksmax-seed -dir ./seed`) upserts the shared catalogs (foods, exercises, skincare products, hairstyles) by slug.
- `make seed-demo` (`looksmax-seed -demo`) runs after the catalogs and (re)creates three demo accounts (locale `id`, Asia/Jakarta, onboarding completed) with ~60 days of history ending today: body metrics, food logs, a workout program with sessions/sets/PRs, AM/PM skincare routine and skin logs, two plans with task completions (XP, streak, habit grid), a hair recommendation, coach conversations, memories, personal-search documents and analytics events (the analytics views are refreshed at the end). No LLM or embedding API is called; face analyses and photos are not seeded.
  - Accounts: `demo.rafi@`, `demo.nadia@`, `demo.dimas@` + `-demo-domain` (env `DEMO_EMAIL_DOMAIN`, default `looksmax.app`); one shared password `-demo-password` (env `DEMO_PASSWORD`, default `LooksmaxDemo2026!`), printed at the end with row counts. `-demo-days` (default 60) sets the history length.
  - Idempotent: an existing demo account (marked with `profiles.consents.demo_seed`) is deleted like `DELETE /me` (plus its analytics events) and recreated, so re-running refreshes the data to end today and never duplicates rows. An account that uses a demo email but was not created by the seeder is refused unless `-demo-force` is given.
  - Uses `DATABASE_URL` (runtime role; every per-user row is written in `db.WithUserTx`) and `DATABASE_OWNER_URL` (only to delete the old account's analytics events). Production: `deploy/prod/deploy.sh <host> --demo`.
