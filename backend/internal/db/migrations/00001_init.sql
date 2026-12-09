-- +goose Up
-- +goose StatementBegin

-- Runtime roles get table privileges through default privileges of the owner role.
ALTER DEFAULT PRIVILEGES FOR ROLE looksmax_owner IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO looksmax_app;
ALTER DEFAULT PRIVILEGES FOR ROLE looksmax_owner IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO looksmax_app;

CREATE SCHEMA IF NOT EXISTS analytics;
GRANT USAGE ON SCHEMA analytics TO looksmax_analytics;
ALTER DEFAULT PRIVILEGES FOR ROLE looksmax_owner IN SCHEMA analytics
    GRANT SELECT ON TABLES TO looksmax_analytics;

-- imm_array_to_string is an IMMUTABLE wrapper so arrays can feed generated tsvector columns.
CREATE FUNCTION imm_array_to_string(text[], text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$ SELECT array_to_string($1, $2) $$;

-- app_current_user_id returns the user bound to the current transaction by db.WithUserTx,
-- or NULL when no user is bound (which makes every RLS policy below match nothing).
CREATE FUNCTION app_current_user_id() RETURNS uuid
    LANGUAGE sql STABLE
AS $$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;

-- ---------------------------------------------------------------------------
-- Identity
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL,
    password_hash text NOT NULL,
    display_name  text NOT NULL DEFAULT '',
    locale        text NOT NULL DEFAULT 'en' CHECK (locale IN ('en', 'id')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE refresh_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  text NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id);

CREATE TABLE profiles (
    user_id                 uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    onboarding_step         int NOT NULL DEFAULT 0,
    onboarding_completed_at timestamptz,
    sex                     text CHECK (sex IN ('male', 'female')),
    birth_date              date,
    height_cm               numeric(5, 1),
    weight_kg               numeric(5, 1),
    activity_level          text CHECK (activity_level IN ('sedentary', 'light', 'moderate', 'active', 'very_active')),
    focus_areas             text[] NOT NULL DEFAULT '{}',
    primary_goal            text,
    daily_minutes           int,
    budget_tier             text CHECK (budget_tier IN ('low', 'mid', 'high')),
    fitness                 jsonb NOT NULL DEFAULT '{}', -- level, days_per_week, session_minutes, equipment[], injuries[], parq{}
    skin                    jsonb NOT NULL DEFAULT '{}', -- quiz answers, skin_type, concerns[]
    hair                    jsonb NOT NULL DEFAULT '{}', -- texture, length, density, concerns[]
    lifestyle               jsonb NOT NULL DEFAULT '{}', -- sleep_hours, water_liters, smoking, diet{halal,vegetarian,allergies[]}
    consents                jsonb NOT NULL DEFAULT '{}', -- age_confirmed, photo_storage, disclaimer (with timestamps)
    timezone                text NOT NULL DEFAULT 'Asia/Jakarta',
    dashboard_layout        jsonb NOT NULL DEFAULT '[]',
    xp                      int NOT NULL DEFAULT 0,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Media and analyses
-- ---------------------------------------------------------------------------
CREATE TABLE photos (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind            text NOT NULL CHECK (kind IN ('face_front', 'face_side', 'face_45', 'body', 'skin', 'hair', 'food', 'product', 'progress', 'chat')),
    storage_key     text NOT NULL,          -- original, EXIF stripped
    analysis_key    text,                   -- resized copy sent to vision models; annotation coordinates refer to it
    content_type    text NOT NULL,
    width           int NOT NULL,
    height          int NOT NULL,
    analysis_width  int,
    analysis_height int,
    taken_at        timestamptz NOT NULL DEFAULT now(),
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX photos_user_kind_idx ON photos (user_id, kind, taken_at DESC);

CREATE TABLE analyses (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind           text NOT NULL CHECK (kind IN ('face', 'skin', 'hair', 'product', 'baseline')),
    status         text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'rejected')),
    photo_ids      uuid[] NOT NULL DEFAULT '{}',
    result         jsonb,
    scores         jsonb,
    annotations    jsonb,
    prompt_version text,
    model          text,
    error          text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    completed_at   timestamptz
);
CREATE INDEX analyses_user_kind_idx ON analyses (user_id, kind, created_at DESC);

-- ---------------------------------------------------------------------------
-- Plans and daily tasks
-- ---------------------------------------------------------------------------
CREATE TABLE plans (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    summary        jsonb NOT NULL DEFAULT '{}',
    starts_on      date NOT NULL DEFAULT current_date,
    ends_on        date,
    prompt_version text,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX plans_one_active_per_user ON plans (user_id) WHERE status = 'active';

CREATE TABLE plan_tasks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id     uuid NOT NULL REFERENCES plans (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    module      text NOT NULL CHECK (module IN ('skin', 'hair', 'nutrition', 'workout', 'face', 'lifestyle', 'grooming')),
    title       text NOT NULL,
    description text NOT NULL DEFAULT '',
    slot        text NOT NULL DEFAULT 'anytime' CHECK (slot IN ('am', 'pm', 'anytime')),
    schedule    jsonb NOT NULL DEFAULT '{"type":"daily"}', -- {"type":"daily"} | {"type":"weekly","days":[1,3,5]} (ISO weekdays)
    xp          int NOT NULL DEFAULT 10,
    sort        int NOT NULL DEFAULT 0,
    active      boolean NOT NULL DEFAULT true,
    source_ref  jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX plan_tasks_user_idx ON plan_tasks (user_id, active);

CREATE TABLE task_completions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id      uuid NOT NULL REFERENCES plan_tasks (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    completed_on date NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (task_id, completed_on)
);
CREATE INDEX task_completions_user_day_idx ON task_completions (user_id, completed_on);

-- ---------------------------------------------------------------------------
-- Shared catalogs (readable by every user, written by seeds / definer functions)
-- ---------------------------------------------------------------------------
CREATE TABLE foods (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug               text NOT NULL UNIQUE,
    name               text NOT NULL,            -- canonical English name
    local_name         text,                     -- Indonesian name when applicable
    aliases            text[] NOT NULL DEFAULT '{}',
    category           text NOT NULL,
    kcal_per_100g      numeric(7, 2) NOT NULL,
    protein_per_100g   numeric(6, 2) NOT NULL,
    carbs_per_100g     numeric(6, 2) NOT NULL,
    fat_per_100g       numeric(6, 2) NOT NULL,
    fiber_per_100g     numeric(6, 2) NOT NULL DEFAULT 0,
    default_serving_g  numeric(7, 2) NOT NULL DEFAULT 100,
    serving_label      text NOT NULL DEFAULT '100 g',
    source             text NOT NULL DEFAULT 'seed',
    search_tsv         tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', coalesce(name, '') || ' ' || coalesce(local_name, '') || ' ' || imm_array_to_string(aliases, ' ') || ' ' || category)
    ) STORED,
    embedding          vector(1024),
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX foods_tsv_idx ON foods USING gin (search_tsv);
CREATE INDEX foods_embedding_idx ON foods USING hnsw (embedding vector_cosine_ops);

CREATE TABLE food_aliases (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    food_id    uuid NOT NULL REFERENCES foods (id) ON DELETE CASCADE,
    alias      text NOT NULL,
    hits       int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (food_id, alias)
);

CREATE TABLE hairstyles (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug                text NOT NULL UNIQUE,
    name                text NOT NULL,
    description         text NOT NULL,
    face_shapes         text[] NOT NULL DEFAULT '{}',
    hair_textures       text[] NOT NULL DEFAULT '{}',
    lengths             text[] NOT NULL DEFAULT '{}',
    maintenance         text NOT NULL CHECK (maintenance IN ('low', 'medium', 'high')),
    barber_instructions jsonb NOT NULL DEFAULT '{}',
    styling             text NOT NULL DEFAULT '',
    tags                text[] NOT NULL DEFAULT '{}',
    search_tsv          tsvector GENERATED ALWAYS AS (
        to_tsvector('english', name || ' ' || description || ' ' || imm_array_to_string(tags, ' '))
    ) STORED,
    embedding           vector(1024),
    created_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX hairstyles_tsv_idx ON hairstyles USING gin (search_tsv);
CREATE INDEX hairstyles_embedding_idx ON hairstyles USING hnsw (embedding vector_cosine_ops);

CREATE TABLE exercises (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              text NOT NULL UNIQUE,
    name              text NOT NULL,
    description       text NOT NULL DEFAULT '',
    category          text NOT NULL CHECK (category IN ('strength', 'cardio', 'mobility', 'posture', 'core')),
    primary_muscles   text[] NOT NULL DEFAULT '{}',
    secondary_muscles text[] NOT NULL DEFAULT '{}',
    equipment         text[] NOT NULL DEFAULT '{}',   -- empty = bodyweight
    level             text NOT NULL CHECK (level IN ('beginner', 'intermediate', 'advanced')),
    cues              text[] NOT NULL DEFAULT '{}',
    contraindications text[] NOT NULL DEFAULT '{}',
    met               numeric(4, 1) NOT NULL DEFAULT 5.0,
    tags              text[] NOT NULL DEFAULT '{}',
    search_tsv        tsvector GENERATED ALWAYS AS (
        to_tsvector('english', name || ' ' || description || ' ' || imm_array_to_string(primary_muscles, ' ') || ' ' || imm_array_to_string(equipment, ' ') || ' ' || imm_array_to_string(tags, ' '))
    ) STORED,
    embedding         vector(1024),
    created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX exercises_tsv_idx ON exercises USING gin (search_tsv);
CREATE INDEX exercises_embedding_idx ON exercises USING hnsw (embedding vector_cosine_ops);

CREATE TABLE skincare_products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_by  uuid REFERENCES users (id) ON DELETE SET NULL, -- NULL for seeded products
    name        text NOT NULL,
    brand       text NOT NULL DEFAULT '',
    category    text NOT NULL,   -- cleanser, moisturizer, sunscreen, serum, toner, exfoliant, treatment, other
    price_tier  text CHECK (price_tier IN ('low', 'mid', 'high')),
    ingredients text[] NOT NULL DEFAULT '{}',
    actives     text[] NOT NULL DEFAULT '{}',
    description text NOT NULL DEFAULT '',
    search_tsv  tsvector GENERATED ALWAYS AS (
        to_tsvector('english', brand || ' ' || name || ' ' || category || ' ' || imm_array_to_string(actives, ' '))
    ) STORED,
    embedding   vector(1024),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX skincare_products_tsv_idx ON skincare_products USING gin (search_tsv);
CREATE INDEX skincare_products_embedding_idx ON skincare_products USING hnsw (embedding vector_cosine_ops);

-- ---------------------------------------------------------------------------
-- Skincare and hair (per user)
-- ---------------------------------------------------------------------------
CREATE TABLE skincare_routines (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    slot       text NOT NULL CHECK (slot IN ('am', 'pm')),
    steps      jsonb NOT NULL DEFAULT '[]', -- [{order, category, product_id?, name, instructions, frequency}]
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, slot)
);

CREATE TABLE user_products (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    product_id uuid NOT NULL REFERENCES skincare_products (id) ON DELETE CASCADE,
    status     text NOT NULL DEFAULT 'using' CHECK (status IN ('using', 'wishlist', 'stopped', 'scanned')),
    photo_id   uuid REFERENCES photos (id) ON DELETE SET NULL,
    analysis   jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, product_id)
);

CREATE TABLE skin_logs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    photo_id    uuid REFERENCES photos (id) ON DELETE SET NULL,
    condition   smallint CHECK (condition BETWEEN 1 AND 5),
    notes       text NOT NULL DEFAULT '',
    annotations jsonb,
    logged_on   date NOT NULL DEFAULT current_date,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX skin_logs_user_idx ON skin_logs (user_id, logged_on DESC);

CREATE TABLE hair_recommendations (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    analysis_id    uuid REFERENCES analyses (id) ON DELETE SET NULL,
    result         jsonb NOT NULL, -- {styles:[{hairstyle_id, why, maintenance, barber_card}], routine:[...]}
    prompt_version text,
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Nutrition
-- ---------------------------------------------------------------------------
CREATE TABLE nutrition_targets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    goal        text NOT NULL CHECK (goal IN ('lose', 'maintain', 'gain', 'recomp')),
    bmr         int NOT NULL,
    tdee        int NOT NULL,
    calories    int NOT NULL,
    protein_g   int NOT NULL,
    carbs_g     int NOT NULL,
    fat_g       int NOT NULL,
    fiber_g     int NOT NULL,
    inputs      jsonb NOT NULL DEFAULT '{}',
    computed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX nutrition_targets_user_idx ON nutrition_targets (user_id, computed_at DESC);

CREATE TABLE meal_plans (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    week_start     date NOT NULL,
    status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    plan           jsonb NOT NULL,
    prompt_version text,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE food_scans (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    photo_id       uuid REFERENCES photos (id) ON DELETE SET NULL,
    status         text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'ready', 'rejected', 'failed', 'logged')),
    items          jsonb NOT NULL DEFAULT '[]',
    totals         jsonb NOT NULL DEFAULT '{}',
    message        text,
    model          text,
    prompt_version text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE food_logs (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    meal       text NOT NULL CHECK (meal IN ('breakfast', 'lunch', 'dinner', 'snack')),
    logged_at  timestamptz NOT NULL DEFAULT now(),
    logged_on  date NOT NULL DEFAULT current_date,
    source     text NOT NULL CHECK (source IN ('photo', 'text', 'manual', 'coach')),
    scan_id    uuid REFERENCES food_scans (id) ON DELETE SET NULL,
    photo_id   uuid REFERENCES photos (id) ON DELETE SET NULL,
    note       text NOT NULL DEFAULT '',
    totals     jsonb NOT NULL DEFAULT '{}', -- {kcal, protein_g, carbs_g, fat_g, fiber_g}
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE INDEX food_logs_user_day_idx ON food_logs (user_id, logged_on DESC);

CREATE TABLE food_log_items (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    food_log_id uuid NOT NULL REFERENCES food_logs (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    food_id     uuid REFERENCES foods (id) ON DELETE SET NULL,
    name        text NOT NULL,
    grams       numeric(7, 1) NOT NULL,
    kcal        numeric(7, 1) NOT NULL,
    protein_g   numeric(6, 1) NOT NULL,
    carbs_g     numeric(6, 1) NOT NULL,
    fat_g       numeric(6, 1) NOT NULL,
    fiber_g     numeric(6, 1) NOT NULL DEFAULT 0,
    estimated   boolean NOT NULL DEFAULT false,
    box         jsonb,          -- normalized [x1,y1,x2,y2] in 0..1 of the analysis image
    ai_original jsonb,          -- what the model proposed before user edits
    sort        int NOT NULL DEFAULT 0
);
CREATE INDEX food_log_items_log_idx ON food_log_items (food_log_id);

-- ---------------------------------------------------------------------------
-- Workouts
-- ---------------------------------------------------------------------------
CREATE TABLE workout_programs (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text NOT NULL,
    goal           text NOT NULL,
    status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    weeks          int NOT NULL DEFAULT 4,
    days_per_week  int NOT NULL,
    notes          text NOT NULL DEFAULT '',
    prompt_version text,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX workout_programs_one_active ON workout_programs (user_id) WHERE status = 'active';

CREATE TABLE workout_program_days (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    program_id uuid NOT NULL REFERENCES workout_programs (id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day_index  int NOT NULL,
    name       text NOT NULL,
    weekday    int CHECK (weekday BETWEEN 1 AND 7),
    exercises  jsonb NOT NULL DEFAULT '[]', -- [{exercise_id, sets, reps_min, reps_max, rpe, rest_seconds, notes}]
    UNIQUE (program_id, day_index)
);

CREATE TABLE workout_sessions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    program_day_id uuid REFERENCES workout_program_days (id) ON DELETE SET NULL,
    started_at     timestamptz NOT NULL DEFAULT now(),
    ended_at       timestamptz,
    notes          text NOT NULL DEFAULT '',
    est_kcal       int,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workout_sessions_user_idx ON workout_sessions (user_id, started_at DESC);

CREATE TABLE workout_sets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id  uuid NOT NULL REFERENCES workout_sessions (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    exercise_id uuid NOT NULL REFERENCES exercises (id),
    set_index   int NOT NULL,
    reps        int NOT NULL CHECK (reps >= 0),
    weight_kg   numeric(6, 2) NOT NULL DEFAULT 0,
    rpe         numeric(3, 1) CHECK (rpe BETWEEN 1 AND 10),
    is_warmup   boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workout_sets_user_ex_idx ON workout_sets (user_id, exercise_id, created_at DESC);

CREATE TABLE personal_records (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    exercise_id uuid NOT NULL REFERENCES exercises (id),
    metric      text NOT NULL CHECK (metric IN ('e1rm', 'max_weight', 'max_reps')),
    value       numeric(7, 2) NOT NULL,
    set_id      uuid REFERENCES workout_sets (id) ON DELETE SET NULL,
    achieved_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX personal_records_user_idx ON personal_records (user_id, exercise_id, metric, achieved_at DESC);

CREATE TABLE body_metrics (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    measured_on  date NOT NULL,
    weight_kg    numeric(5, 1),
    body_fat_pct numeric(4, 1),
    waist_cm     numeric(5, 1),
    neck_cm      numeric(5, 1),
    notes        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, measured_on)
);

-- ---------------------------------------------------------------------------
-- Coach, agent harness, memory
-- ---------------------------------------------------------------------------
CREATE TABLE conversations (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title         text NOT NULL DEFAULT '',
    agent_profile text NOT NULL DEFAULT 'coach',
    parent_id     uuid REFERENCES conversations (id) ON DELETE SET NULL, -- continuation thread after summarization
    summary       text,
    status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'continued', 'archived')),
    memory_extracted_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX conversations_user_idx ON conversations (user_id, updated_at DESC);

CREATE TABLE messages (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id uuid NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    seq             int NOT NULL,
    role            text NOT NULL CHECK (role IN ('user', 'assistant')),
    content         jsonb NOT NULL,   -- normalized llm.Message blocks (incl. opaque provider blocks)
    display         jsonb,            -- UI-only extras: tool chips, action cards, overlays
    provider        text,
    model           text,
    run_id          uuid,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (conversation_id, seq)
);

CREATE TABLE agent_runs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    profile         text NOT NULL,
    conversation_id uuid REFERENCES conversations (id) ON DELETE SET NULL,
    status          text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed', 'cancelled', 'limited')),
    model           text,
    prompt_version  text,
    steps           int NOT NULL DEFAULT 0,
    input_tokens    int NOT NULL DEFAULT 0,
    output_tokens   int NOT NULL DEFAULT 0,
    cost_usd        numeric(10, 6) NOT NULL DEFAULT 0,
    latency_ms      int,
    safety_flags    text[] NOT NULL DEFAULT '{}',
    error           text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    finished_at     timestamptz
);
CREATE INDEX agent_runs_user_idx ON agent_runs (user_id, created_at DESC);
CREATE INDEX agent_runs_created_idx ON agent_runs (created_at DESC);

CREATE TABLE agent_steps (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id        uuid NOT NULL REFERENCES agent_runs (id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    step_index    int NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('llm', 'tool')),
    name          text NOT NULL,
    input         jsonb,
    output        jsonb,
    status        text NOT NULL CHECK (status IN ('ok', 'error', 'invalid_input', 'timeout', 'pending_approval')),
    latency_ms    int,
    input_tokens  int,
    output_tokens int,
    error         text,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_steps_run_idx ON agent_steps (run_id, step_index);

CREATE TABLE llm_calls (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid REFERENCES users (id) ON DELETE CASCADE,
    task          text NOT NULL,
    provider      text NOT NULL,
    model         text NOT NULL,
    status        text NOT NULL CHECK (status IN ('ok', 'error', 'refusal', 'repaired')),
    input_tokens  int NOT NULL DEFAULT 0,
    output_tokens int NOT NULL DEFAULT 0,
    cost_usd      numeric(10, 6) NOT NULL DEFAULT 0,
    latency_ms    int NOT NULL DEFAULT 0,
    error         text,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX llm_calls_user_day_idx ON llm_calls (user_id, created_at DESC);

CREATE TABLE pending_actions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    conversation_id uuid REFERENCES conversations (id) ON DELETE SET NULL,
    run_id          uuid REFERENCES agent_runs (id) ON DELETE SET NULL,
    kind            text NOT NULL,     -- e.g. plan_change, routine_change, workout_change
    summary         text NOT NULL,
    payload         jsonb NOT NULL,
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'applied', 'failed', 'expired')),
    result          jsonb,
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz
);
CREATE INDEX pending_actions_user_idx ON pending_actions (user_id, status, created_at DESC);

CREATE TABLE undo_entries (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        text NOT NULL,      -- e.g. food_log, workout_set, memory
    target_id   uuid NOT NULL,
    payload     jsonb NOT NULL DEFAULT '{}',
    expires_at  timestamptz NOT NULL DEFAULT now() + interval '24 hours',
    undone_at   timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_memories (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind          text NOT NULL CHECK (kind IN ('preference', 'constraint', 'goal', 'insight', 'event')),
    content       text NOT NULL,
    importance    smallint NOT NULL DEFAULT 3 CHECK (importance BETWEEN 1 AND 5),
    source        jsonb NOT NULL DEFAULT '{}', -- {type: chat|extractor|user, conversation_id?, message_id?}
    embedding     vector(1024),
    superseded_by uuid REFERENCES user_memories (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);
CREATE INDEX user_memories_user_idx ON user_memories (user_id) WHERE deleted_at IS NULL AND superseded_by IS NULL;
CREATE INDEX user_memories_embedding_idx ON user_memories USING hnsw (embedding vector_cosine_ops);

CREATE TABLE user_documents (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('food_log', 'skin_log', 'workout', 'note', 'chat', 'analysis', 'body_metric')),
    source_id   uuid NOT NULL,
    content     text NOT NULL,
    occurred_at timestamptz NOT NULL,
    search_tsv  tsvector GENERATED ALWAYS AS (to_tsvector('simple', content)) STORED,
    embedding   vector(1024),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, source_id)
);
CREATE INDEX user_documents_user_idx ON user_documents (user_id, occurred_at DESC);
CREATE INDEX user_documents_tsv_idx ON user_documents USING gin (search_tsv);
CREATE INDEX user_documents_embedding_idx ON user_documents USING hnsw (embedding vector_cosine_ops);

CREATE TABLE ai_feedback (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_kind text NOT NULL,   -- message, analysis, plan, food_scan, meal_plan, workout_program, hair_recommendation
    target_id   uuid NOT NULL,
    rating      smallint NOT NULL CHECK (rating IN (-1, 1)),
    comment     text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, target_kind, target_id)
);

-- ---------------------------------------------------------------------------
-- Jobs and analytics
-- ---------------------------------------------------------------------------
CREATE TABLE jobs (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid REFERENCES users (id) ON DELETE CASCADE, -- NULL for system jobs
    kind         text NOT NULL,
    payload      jsonb NOT NULL DEFAULT '{}',
    status       text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    attempts     int NOT NULL DEFAULT 0,
    max_attempts int NOT NULL DEFAULT 3,
    run_at       timestamptz NOT NULL DEFAULT now(),
    locked_at    timestamptz,
    progress     jsonb,
    result       jsonb,
    error        text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX jobs_queue_idx ON jobs (status, run_at) WHERE status = 'queued';
CREATE INDEX jobs_user_idx ON jobs (user_id, created_at DESC);

CREATE TABLE analytics_events (
    id          bigserial PRIMARY KEY,
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    session_id  text,
    name        text NOT NULL,
    props       jsonb NOT NULL DEFAULT '{}',
    source      text NOT NULL DEFAULT 'server' CHECK (source IN ('server', 'client')),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    received_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX analytics_events_name_time_idx ON analytics_events (name, occurred_at);
CREATE INDEX analytics_events_user_time_idx ON analytics_events (user_id, occurred_at);
-- The app may only append events; it never reads them back.
REVOKE SELECT, UPDATE, DELETE ON analytics_events FROM looksmax_app;

-- +goose StatementEnd

-- +goose Down
DROP SCHEMA analytics CASCADE;
DROP TABLE IF EXISTS analytics_events, jobs, ai_feedback, user_documents, user_memories, undo_entries, pending_actions,
    llm_calls, agent_steps, agent_runs, messages, conversations, body_metrics, personal_records, workout_sets,
    workout_sessions, workout_program_days, workout_programs, food_log_items, food_logs, food_scans, meal_plans,
    nutrition_targets, hair_recommendations, skin_logs, user_products, skincare_routines, skincare_products,
    exercises, hairstyles, food_aliases, foods, task_completions, plan_tasks, plans, analyses, photos, profiles,
    refresh_tokens, users CASCADE;
DROP FUNCTION IF EXISTS app_current_user_id(), imm_array_to_string(text[], text);
