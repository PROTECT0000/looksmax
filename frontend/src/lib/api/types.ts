// Shared API types. Keep in sync with backend JSON (snake_case on the wire).

export type Locale = 'en' | 'id';

export interface User {
	id: string;
	email: string;
	display_name: string;
	locale: Locale;
	onboarding_step: number;
	onboarding_completed_at: string | null;
	created_at: string;
}

export interface TokenResponse {
	access_token: string;
	expires_at: string;
	user: User;
}

export interface ApiErrorBody {
	error: { code: string; message: string; details?: unknown };
}

/** Normalized 0..1 coordinates relative to the analysis image (see backend internal/ai/vision). */
export interface Annotation {
	id: string;
	kind: 'box' | 'point' | 'line' | 'polygon';
	label: string;
	category?: string;
	coords: number[];
	confidence?: number;
	payload?: unknown;
}

export interface Job<T = unknown> {
	id: string;
	kind: string;
	status: 'queued' | 'running' | 'succeeded' | 'failed';
	progress?: { stage?: string; message?: string; percent?: number } | null;
	result?: T | null;
	error?: string | null;
}

/** Agent SSE events (backend internal/agent EventType). */
export type AgentEvent =
	| { type: 'run_started'; data: { run_id: string } }
	| { type: 'text_delta'; data: { text: string } }
	| { type: 'tool_started'; data: { tool_use_id: string; name: string; label: string } }
	| { type: 'tool_finished'; data: { tool_use_id: string; name: string; status: string; display?: unknown } }
	| { type: 'action_proposed'; data: { action_id: string; kind: string; summary: string; payload: unknown } }
	| { type: 'card'; data: { kind: string; data: unknown } }
	| { type: 'safety'; data: { categories: string[] } }
	| { type: 'message_done'; data: { message_id?: string; run_id: string; status: string } }
	| { type: 'error'; data: { code?: string; message: string } };

// ---------------------------------------------------------------------------
// Domain types (docs/API.md). Optional fields are defensive: render gracefully when missing.
// ---------------------------------------------------------------------------

export interface Photo {
	id: string;
	kind: PhotoKind;
	url: string;
	width?: number;
	height?: number;
	analysis_width: number;
	analysis_height: number;
	taken_at?: string;
}

export type PhotoKind =
	| 'face_front'
	| 'face_side'
	| 'face_45'
	| 'body'
	| 'skin'
	| 'hair'
	| 'food'
	| 'product'
	| 'progress'
	| 'chat'
	| 'hair_preview';

export interface JobRef {
	job_id: string;
}

// Onboarding
export type FocusArea = 'face' | 'skin' | 'hair' | 'body' | 'nutrition';
export type ActivityLevel = 'sedentary' | 'light' | 'moderate' | 'active' | 'very_active';
export type Equipment = 'gym' | 'dumbbells' | 'barbell' | 'kettlebell' | 'bands' | 'pullup_bar' | 'bench' | 'none';
export interface ParQ {
	chest_pain: boolean;
	dizziness: boolean;
	heart_condition: boolean;
	joint_problem: boolean;
	blood_pressure_medication: boolean;
	other_reason: boolean;
}
export interface OnboardingState {
	step: number;
	completed_at: string | null;
	data: Record<string, unknown>;
}
export interface BaselineResult {
	analysis_id: string;
	plan_id: string;
}

// Face analysis
export interface Scores {
	overall: number;
	potential: number;
	skin: number;
	jawline: number;
	hair: number;
	grooming: number;
	facial_leanness: number;
	symmetry: number;
}
export interface Improvement {
	area: string;
	title: string;
	detail: string;
	kind: 'softmax' | 'professional';
	priority: 1 | 2 | 3;
	timeframe: string;
}
export interface AnalysisPhoto {
	id: string;
	kind: PhotoKind;
	url: string;
	analysis_width: number;
	analysis_height: number;
}
export interface Analysis {
	id: string;
	kind: string;
	status: string;
	created_at: string;
	photos: AnalysisPhoto[];
	scores: Scores;
	result: {
		face_shape: string;
		summary: string;
		photo_quality: { ok: boolean; issues: string[] };
		strengths: { title: string; detail: string }[];
		improvements: Improvement[];
		quick_wins: string[];
		thirds: { upper: number; middle: number; lower: number };
		tier?: TierInfo;
	};
	annotations: Record<string, Annotation[]>;
}
export interface AnalysisSummary {
	id: string;
	kind: string;
	status: string;
	created_at: string;
	scores: Scores | null;
}
export interface AnalysisCompare {
	a: Analysis;
	b: Analysis;
	delta: Partial<Scores>;
}

// Plan, tasks, dashboard
export type TaskModule = 'skin' | 'hair' | 'nutrition' | 'workout' | 'face' | 'lifestyle' | 'grooming';
export type Slot = 'am' | 'pm' | 'anytime';
export interface Task {
	id: string;
	module: TaskModule;
	title: string;
	description: string;
	slot: Slot;
	xp: number;
}
export interface TodayTasks {
	date: string;
	tasks: (Task & { completed: boolean })[];
	streak: number;
	xp: number;
	level: number;
	level_progress: number;
}
export interface TaskCompleteResult {
	xp: number;
	level: number;
	streak: number;
}
export interface Plan {
	id: string;
	starts_on: string;
	ends_on: string;
	summary: { headline: string; focus: string[]; notes: string };
	tasks: Task[];
}
export type InsightKey = 'tasks' | 'calories' | 'macros' | 'weight_trend' | 'workouts_week' | 'habit_grid' | 'looks_score';
export interface TargetConsumed {
	target: number;
	consumed: number;
}
export interface WeightPoint {
	date: string;
	weight_kg: number | null;
	trend_kg: number | null;
}
export interface Dashboard {
	layout: InsightKey[];
	insights: {
		calories?: { target: number; consumed: number; remaining: number };
		macros?: { protein: TargetConsumed; carbs: TargetConsumed; fat: TargetConsumed };
		weight_trend?: { points: WeightPoint[]; change_7d: number | null };
		workouts_week?: { done: number; planned: number; volume_kg: number };
		habit_grid?: { days: HabitDay[] };
		looks_score?: { points: { date: string; overall: number }[]; latest: number | null; potential: number | null };
		tasks?: unknown;
	};
}
export interface HabitDay {
	date: string;
	completed: number;
	total: number;
}

// Skincare
export type Frequency = 'daily' | '2-3x_week' | 'weekly';
export interface RoutineStep {
	order: number;
	category: string;
	name: string;
	product_id?: string | null;
	instructions: string;
	frequency: Frequency;
	/** Set by the server when the product is prescription-only. */
	rx?: boolean;
	/** The user confirmed they will use it only with a doctor's prescription. */
	rx_accepted?: boolean;
}
export interface SkinRoutine {
	skin_type: string;
	concerns: string[];
	am: RoutineStep[];
	pm: RoutineStep[];
}
export interface Conflict {
	a: string;
	b: string;
	severity: 'high' | 'medium' | 'low';
	reason: string;
	advice: string;
}
export interface Product {
	id: string;
	name: string;
	brand: string;
	category: string;
	price_tier: string;
	ingredients: string[] | string;
	actives: string[];
	description: string;
	/** Prescription-only (obat keras). */
	rx?: boolean;
}
export interface ProductScan {
	product: Product;
	fit: { score: number; summary: string; good: string[]; watch: string[] };
	conflicts: Conflict[];
	photo: Photo;
	annotations: Annotation[];
}
export interface SkinLog {
	id: string;
	logged_on: string;
	condition: number;
	notes: string;
	photo?: Photo | null;
	annotations?: Annotation[] | null;
}

// Hair
export interface Hairstyle {
	id: string;
	slug: string;
	name: string;
	description: string;
	face_shapes: string[];
	hair_textures: string[];
	lengths: string[];
	maintenance: string;
	tags: string[];
}
export interface BarberCard {
	summary: string;
	top: string;
	sides: string;
	back: string;
	fade: string;
	clipper_guard: string;
	finish: string;
	ask_for: string;
}
export interface HairRecommendations {
	id: string;
	created_at: string;
	styles: { hairstyle: Hairstyle; why: string; fit_score: number; barber_card: BarberCard; styling: string }[];
	routine: { title: string; detail: string; frequency: string }[];
	hairline_note?: string | null;
}
export interface HairPreview {
	id: string;
	hairstyle_id: string;
	photo: Photo;
	source_photo?: Photo | null;
	provider: 'openrouter' | 'placeholder';
	created_at: string;
}
export interface HairPreviews {
	provider: 'openrouter' | 'placeholder';
	previews: HairPreview[];
}

// Nutrition
export interface Macros {
	kcal: number;
	protein_g: number;
	carbs_g: number;
	fat_g: number;
	fiber_g: number;
	/** Total sugars in g; null/absent when unknown (e.g. items logged before sugar was tracked). */
	sugar_g?: number | null;
	/** Sodium in mg; null/absent when unknown. */
	sodium_mg?: number | null;
}
export interface Targets {
	goal: string;
	bmr: number;
	tdee: number;
	calories: number;
	protein_g: number;
	carbs_g: number;
	fat_g: number;
	fiber_g: number;
	/** Daily upper limits (WHO guidance), not goals: stay under them. */
	sugar_limit_g?: number;
	sodium_limit_mg?: number;
}
export type Meal = 'breakfast' | 'lunch' | 'dinner' | 'snack';
export interface FoodLogItem extends Macros {
	id: string;
	name: string;
	grams: number;
	estimated: boolean;
	box?: number[] | null;
}
export interface FoodLog {
	id: string;
	meal: Meal;
	logged_at: string;
	source: string;
	photo?: Photo | null;
	note: string;
	totals: Macros;
	items: FoodLogItem[];
}
export interface NutritionDay {
	date: string;
	targets: Targets;
	totals: Macros;
	remaining: Macros;
	logs: FoodLog[];
}
export interface NutritionHistory {
	days: ({ date: string } & Macros)[];
	average_kcal: number;
	weight: WeightPoint[];
}
export interface Food {
	id: string;
	name: string;
	local_name?: string | null;
	category: string;
	kcal_per_100g: number;
	protein_per_100g: number;
	carbs_per_100g: number;
	fat_per_100g: number;
	fiber_per_100g: number;
	sugar_per_100g?: number | null;
	sodium_mg_per_100g?: number | null;
	default_serving_g: number;
	serving_label: string;
}
export interface PlannedMeal {
	meal: Meal;
	name: string;
	description: string;
	items: { name: string; grams: number }[];
	kcal: number;
	protein_g: number;
	carbs_g: number;
	fat_g: number;
}
export interface MealPlan {
	id: string;
	week_start: string;
	days: { date: string; meals: PlannedMeal[] }[];
	tips: string[];
}

// Food Lens
export type Box = [number, number, number, number];
export interface FoodLensItem {
	id: string;
	name: string;
	local_name?: string | null;
	box: Box;
	grams: number;
	household?: string | null;
	cooking?: string | null;
	hidden_calories: string[];
	confidence: number;
	food_id?: string | null;
	match_similarity?: number | null;
	estimated: boolean;
	nutrition: Macros;
	per_100g: Macros;
}
export interface FoodScan {
	id: string;
	status: 'ready' | 'rejected' | 'failed' | 'logged';
	message?: string | null;
	photo: { id: string; url: string; analysis_width: number; analysis_height: number };
	items: FoodLensItem[];
	totals: Macros;
	day: { target_kcal: number; consumed_kcal: number; remaining_kcal: number };
}
/** A meal the coach prepared but did not save (card kind "food_draft"); the user reviews and saves it in Nutrition. */
export interface FoodDraft {
	meal: Meal;
	date: string;
	items: { food_id: string | null; name: string; grams: number; nutrition: Macros; estimated: boolean }[];
	totals: Macros;
}
export interface FoodLensEdit {
	id: string;
	name: string;
	grams: number;
	food_id?: string | null;
	box: Box;
	removed?: boolean;
}

// Workout
export interface ExerciseRef {
	id: string;
	slug: string;
	name: string;
	primary_muscles: string[];
	equipment: string[] | string;
}
export interface Exercise extends ExerciseRef {
	description: string;
	category: string;
	secondary_muscles: string[];
	level: string;
	cues: string[];
	contraindications: string[];
	similarity?: number;
}
export interface ProgramExercise {
	exercise: ExerciseRef;
	sets: number;
	reps_min: number;
	reps_max: number;
	rpe: number;
	rest_seconds: number;
	notes: string;
}
export interface ProgramDay {
	id: string;
	day_index: number;
	name: string;
	weekday?: number | null;
	exercises: ProgramExercise[];
}
export interface Program {
	id: string;
	name: string;
	goal: string;
	days_per_week: number;
	weeks: number;
	notes: string;
	days: ProgramDay[];
}
export interface WorkoutSet {
	id: string;
	exercise_id: string;
	set_index: number;
	reps: number;
	weight_kg: number;
	rpe?: number | null;
	is_warmup: boolean;
}
export interface SessionExercise {
	exercise: ExerciseRef;
	target: { sets: number; reps_min: number; reps_max: number; rpe: number; rest_seconds: number };
	suggestion: { weight_kg: number; reps: number; note: string } | null;
	sets: WorkoutSet[];
}
export interface WorkoutSession {
	id: string;
	started_at: string;
	ended_at?: string | null;
	day?: { id: string; name: string } | null;
	exercises: SessionExercise[];
}
export interface LogSetResult {
	set: WorkoutSet;
	pr?: { metric: string; value: number } | null;
}
export interface FinishResult {
	session: WorkoutSession;
	summary: {
		duration_min: number;
		volume_kg: number;
		sets: number;
		prs: { exercise_name: string; metric: string; value: number }[];
		est_kcal: number;
	};
}
export interface WorkoutHistory {
	sessions: { id: string; date: string; name: string; volume_kg: number; sets: number }[];
	weekly: { week_start: string; volume_kg: number; sessions: number }[];
}
export interface PersonalRecord {
	exercise: ExerciseRef;
	metric: string;
	value: number;
	achieved_at: string;
}

// Progress
export interface BodyMetric {
	date: string;
	weight_kg: number | null;
	trend_kg: number | null;
	body_fat_pct: number | null;
	waist_cm: number | null;
}
export interface ProgressOverview {
	photos: Photo[];
	analyses: { id: string; created_at: string; scores: Scores | null }[];
	metrics: BodyMetric[];
	strength: { exercise: ExerciseRef; points: { date: string; e1rm: number }[] }[];
}

// Coach
export interface Conversation {
	id: string;
	title: string;
	updated_at: string;
}
export interface Display {
	kind: 'tool_call' | 'action' | 'card' | 'undo' | 'web_search' | 'sources' | 'search_results';
	tool_name?: string;
	tool_use_id?: string;
	data: unknown;
}
export interface ChatMessage {
	id: string;
	role: 'user' | 'assistant';
	text: string;
	photos?: Photo[] | null;
	displays: Display[];
	created_at: string;
}
export interface ActionResult {
	status: string;
	result: unknown;
}

// Memory & search
export interface Memory {
	id: string;
	kind: string;
	content: string;
	importance: number;
	source: string;
	created_at: string;
}
export interface Note {
	id: string;
	title: string;
	body: string;
	created_at: string;
	updated_at: string;
}
export interface SearchHit {
	kind: string;
	source_id: string;
	snippet: string;
	occurred_at: string;
	score: number;
}

/** Looksmaxxing-style tier computed by the backend from the honest overall score (internal/analysis/tier.go). */
export interface Tier {
	code: string;
	label: string;
	rank: number;
	min: number;
	max: number;
}
export interface TierInfo {
	current: Tier;
	potential: Tier;
	ladder: Tier[];
}
