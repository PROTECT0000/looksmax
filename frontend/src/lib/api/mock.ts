// Dev-only mock backend. Enabled with VITE_MOCK=1 (`VITE_MOCK=1 npm run dev`); never bundled in production
// because client.ts only imports it behind `import.meta.env.VITE_MOCK === '1'`, which Vite folds to false.
import { faceArt, plateArt } from '#lib/components/landing/art.js';
import { addDays, isoDate } from '#lib/util/date.js';
import type * as T from './types.js';

const today = isoDate();
const now = new Date().toISOString();
let seed = 3;
const rnd = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;

const user: T.User = {
	id: 'u1',
	email: 'demo@example.com',
	display_name: 'Raka',
	locale: 'en',
	onboarding_step: 8,
	onboarding_completed_at: now,
	created_at: now
};

// localStorage.lm_mock_onboarding = '<n>' simulates a user who finished step n of onboarding.
try {
	const n = localStorage.getItem('lm_mock_onboarding');
	if (n !== null) Object.assign(user, { onboarding_step: +n, onboarding_completed_at: null });
} catch {
	/* no storage */
}

const facePhoto: T.Photo = { id: 'ph-face', kind: 'face_front', url: faceArt.src, analysis_width: 600, analysis_height: 800, taken_at: now };
const platePhoto: T.Photo = { id: 'ph-food', kind: 'food', url: plateArt.src, analysis_width: 800, analysis_height: 600, taken_at: now };

const tasks: (T.Task & { completed: boolean })[] = [
	{ id: 't1', module: 'skin', title: 'Gentle cleanser and SPF 50', description: 'Pea-sized cleanser, two fingers of sunscreen.', slot: 'am', xp: 10, completed: true },
	{ id: 't2', module: 'workout', title: 'Push day, 45 minutes', description: 'Follow today’s program.', slot: 'anytime', xp: 30, completed: false },
	{ id: 't3', module: 'nutrition', title: 'Hit 140 g protein', description: 'Spread over 3–4 meals.', slot: 'anytime', xp: 15, completed: false },
	{ id: 't4', module: 'skin', title: 'Retinoid, pea-sized amount', description: 'Skip if irritated.', slot: 'pm', xp: 10, completed: false },
	{ id: 't5', module: 'grooming', title: 'Trim neckline', description: 'Every 10 days.', slot: 'pm', xp: 5, completed: false },
	{ id: 't6', module: 'lifestyle', title: 'Lights out by 23:30', description: '7.5 hours of sleep.', slot: 'pm', xp: 10, completed: false }
];

const weight: T.WeightPoint[] = Array.from({ length: 90 }, (_, i) => {
	const w = 78.6 - i * 0.035 + (rnd() - 0.5) * 1.1;
	return { date: addDays(today, i - 89), weight_kg: i % 9 === 4 ? null : Math.round(w * 10) / 10, trend_kg: Math.round((78.6 - i * 0.035) * 10) / 10 };
});

const macros = (kcal: number, p: number, c: number, f: number, fi = 3): T.Macros => ({ kcal, protein_g: p, carbs_g: c, fat_g: f, fiber_g: fi });
const targets: T.Targets = { goal: 'fat_loss', bmr: 1720, tdee: 2680, calories: 2350, protein_g: 150, carbs_g: 250, fat_g: 78, fiber_g: 30 };

const logs: T.FoodLog[] = [
	{
		id: 'fl1', meal: 'breakfast', logged_at: `${today}T07:40:00`, source: 'text', note: '', photo: null,
		totals: macros(420, 28, 46, 13, 5),
		items: [
			{ id: 'i1', name: 'Oatmeal', grams: 60, ...macros(228, 8, 40, 4, 6), estimated: false },
			{ id: 'i2', name: 'Boiled egg', grams: 100, ...macros(155, 13, 1, 11, 0), estimated: false }
		]
	},
	{
		id: 'fl2', meal: 'lunch', logged_at: `${today}T12:30:00`, source: 'foodlens', note: '', photo: platePhoto,
		totals: macros(631, 30, 64, 28, 4),
		items: [
			{ id: 'i3', name: 'Nasi putih', grams: 150, ...macros(195, 4, 43, 0.4, 0.6), estimated: false },
			{ id: 'i4', name: 'Rendang', grams: 90, ...macros(176, 17, 4, 10, 1), estimated: false },
			{ id: 'i5', name: 'Gulai nangka', grams: 100, ...macros(120, 2, 12, 7.5, 3), estimated: true }
		]
	}
];

const lensItems: T.FoodLensItem[] = [
	['Nasi putih', [0.2425, 0.403, 0.4875, 0.657], 150, [130, 2.7, 28.6, 0.3, 0.4], false],
	['Rendang', [0.55, 0.25, 0.731, 0.437], 90, [195, 19, 4.5, 11, 1], false],
	['Telur balado', [0.5875, 0.56, 0.7425, 0.747], 60, [175, 10.8, 5, 12.5, 0.5], false],
	['Gulai nangka', [0.31, 0.677, 0.54, 0.83], 100, [120, 2, 12, 7.5, 3], true],
	['Sambal hijau', [0.35, 0.233, 0.4475, 0.353], 20, [175, 2, 10, 15, 2], false]
].map(([name, box, grams, p, est], i) => {
	const per = p as number[];
	const g = grams as number;
	const per100 = macros(per[0], per[1], per[2], per[3], per[4]);
	const k = g / 100;
	return {
		id: `li${i}`, name: name as string, box: box as T.Box, grams: g, household: i === 0 ? '1 cup' : null, cooking: null,
		hidden_calories: i === 1 ? ['cooking oil', 'coconut milk'] : [], confidence: 0.8, food_id: est ? null : `f${i}`,
		match_similarity: est ? 0.42 : 0.91, estimated: est as boolean,
		nutrition: macros(per[0] * k, per[1] * k, per[2] * k, per[3] * k, per[4] * k), per_100g: per100
	};
});

function scanOf(items: T.FoodLensItem[]): T.FoodScan {
	const sum = (f: (m: T.Macros) => number) => items.reduce((a, i) => a + f(i.nutrition), 0);
	return {
		id: 'scan1', status: 'ready', message: null, photo: { id: platePhoto.id, url: platePhoto.url, analysis_width: 800, analysis_height: 600 },
		items, totals: macros(sum((m) => m.kcal), sum((m) => m.protein_g), sum((m) => m.carbs_g), sum((m) => m.fat_g), sum((m) => m.fiber_g)),
		day: { target_kcal: 2350, consumed_kcal: 1051, remaining_kcal: 1299 }
	};
}

const ex = (id: string, name: string, muscles: string[], equipment: string[]): T.ExerciseRef => ({ id, slug: id, name, primary_muscles: muscles, equipment });
const bench = ex('e1', 'Incline dumbbell press', ['chest'], ['dumbbells', 'bench']);
const lateral = ex('e2', 'Lateral raise', ['side delts'], ['dumbbells']);
const pullup = ex('e3', 'Pull-up', ['lats'], ['pullup_bar']);
const program: T.Program = {
	id: 'p1', name: 'V-taper 3-day', goal: 'aesthetic', days_per_week: 3, weeks: 6, notes: 'Add reps before weight.',
	days: [
		{ id: 'd1', day_index: 0, name: 'Push', weekday: 1, exercises: [
			{ exercise: bench, sets: 3, reps_min: 8, reps_max: 10, rpe: 8, rest_seconds: 120, notes: '' },
			{ exercise: lateral, sets: 4, reps_min: 12, reps_max: 15, rpe: 9, rest_seconds: 60, notes: '' }
		] },
		{ id: 'd2', day_index: 1, name: 'Pull', weekday: 3, exercises: [{ exercise: pullup, sets: 4, reps_min: 6, reps_max: 10, rpe: 8, rest_seconds: 150, notes: '' }] },
		{ id: 'd3', day_index: 2, name: 'Legs', weekday: 5, exercises: [] }
	]
};
let session: T.WorkoutSession | null = null;
function startSession(): T.WorkoutSession {
	return (session = {
		id: 's1', started_at: new Date(Date.now() - 12 * 60000).toISOString(), ended_at: null, day: { id: 'd1', name: 'Push' },
		exercises: program.days[0].exercises.map((e, i) => ({
			exercise: e.exercise,
			target: { sets: e.sets, reps_min: e.reps_min, reps_max: e.reps_max, rpe: e.rpe, rest_seconds: e.rest_seconds },
			suggestion: { weight_kg: 24, reps: 10, note: 'Last time 24 kg × 9. Aim for 10.' },
			sets: i === 0 ? [{ id: 'st1', exercise_id: e.exercise.id, set_index: 1, reps: 10, weight_kg: 24, rpe: 7.5, is_warmup: false }] : []
		}))
	});
}

const scores: T.Scores = { overall: 6.8, potential: 8.1, skin: 7.2, jawline: 6.4, hair: 7.0, grooming: 7.5, facial_leanness: 6.1, symmetry: 8.0 };
const analysis: T.Analysis = {
	id: 'a1', kind: 'face', status: 'succeeded', created_at: now, photos: [facePhoto], scores,
	result: {
		face_shape: 'oval', summary: 'Balanced proportions with a slightly longer lower third. Skin is mostly clear with mild redness on the left cheek.',
		photo_quality: { ok: true, issues: [] },
		strengths: [{ title: 'Even thirds', detail: 'Upper and middle thirds are close to equal.' }, { title: 'Symmetry', detail: 'Eyes and brows sit level.' }],
		improvements: [
			{ area: 'skin', title: 'Calm the redness', detail: 'Gentle cleanser, niacinamide 5%, daily SPF.', kind: 'softmax', priority: 1, timeframe: '4–6 weeks' },
			{ area: 'jawline', title: 'Lower body fat', detail: 'A 300–400 kcal deficit sharpens the jawline.', kind: 'softmax', priority: 2, timeframe: '8–12 weeks' },
			{ area: 'skin', title: 'Persistent redness check', detail: 'If redness lasts, ask a dermatologist about rosacea.', kind: 'professional', priority: 3, timeframe: 'when convenient' }
		],
		quick_wins: ['Shape the brows lightly', 'Matte moisturizer before photos', 'Chin slightly down in photos'],
		thirds: { upper: 0.31, middle: 0.32, lower: 0.37 }
	},
	annotations: {
		'ph-face': [
			{ id: 'an1', kind: 'line', label: 'Hairline', category: 'thirds', coords: [0.2, 0.249, 0.8, 0.249], payload: { title: 'Upper third', detail: '31% of face height.' } },
			{ id: 'an2', kind: 'line', label: 'Brow line', category: 'thirds', coords: [0.18, 0.41, 0.82, 0.41], payload: { title: 'Middle third', detail: '32% of face height.' } },
			{ id: 'an3', kind: 'line', label: 'Nose base', category: 'thirds', coords: [0.2, 0.575, 0.8, 0.575], payload: { title: 'Lower third', detail: '37% of face height.' } },
			{ id: 'an4', kind: 'point', label: 'Chin', category: 'landmark', coords: [0.5, 0.768], payload: { title: 'Chin', detail: 'Soft chin projection.' } },
			{ id: 'an5', kind: 'point', label: 'Redness', category: 'redness', coords: [0.342, 0.569], payload: { title: 'Mild redness', detail: 'Likely irritation.' } }
		]
	}
};

const product: T.Product = { id: 'pr1', name: 'Barrier Repair Serum', brand: 'Northlab', category: 'serum', price_tier: 'mid', ingredients: ['Water', 'Niacinamide', 'Glycerin', 'Fragrance'], actives: ['niacinamide'], description: 'Niacinamide 5% serum.' };

type Handler = (m: RegExpMatchArray, body: unknown, url: URL) => unknown;
const routes: [string, RegExp, Handler][] = [
	['POST', /^\/auth\/(refresh|login|register)$/, () => ({ access_token: 'mock', expires_at: now, user })],
	['POST', /^\/auth\/logout$/, () => undefined],
	['GET', /^\/me$/, () => user],
	['PATCH', /^\/me$/, (_, b) => Object.assign(user, b as object)],
	['POST', /^\/events$/, () => ({ accepted: 1 })],
	['POST', /^\/feedback$/, () => undefined],
	['GET', /^\/jobs\/(.+)$/, (m) => ({ id: m[1], kind: 'mock', status: 'succeeded', progress: { stage: 'done', percent: 100 }, result: { analysis_id: 'a1', plan_id: 'pl1' } })],
	['POST', /^\/photos$/, () => facePhoto],
	['GET', /^\/onboarding$/, () => ({ step: user.onboarding_step, completed_at: user.onboarding_completed_at, data: { focus_areas: ['face', 'body'] } })],
	['PUT', /^\/onboarding\/steps\/(\d)$/, (m, b) => ({ step: +m[1], data: { ...(b as object), skin: { skin_type: 'combination' } } })],
	['POST', /^\/onboarding\/complete$/, () => ({ job_id: 'j1' })],
	['GET', /^\/tasks\/today$/, () => ({ date: today, tasks, streak: 12, xp: 1240, level: 4, level_progress: 0.62 })],
	['POST', /^\/tasks\/(.+)\/complete$/, () => ({ xp: 1255, level: 4, streak: 12 })],
	['DELETE', /^\/tasks\/(.+)\/complete$/, () => ({ xp: 1240, level: 4, streak: 12 })],
	['GET', /^\/dashboard$/, () => ({
		layout: ['tasks', 'calories', 'macros', 'weight_trend', 'workouts_week', 'habit_grid', 'looks_score'],
		insights: {
			calories: { target: 2350, consumed: 1051, remaining: 1299 },
			macros: { protein: { target: 150, consumed: 58 }, carbs: { target: 250, consumed: 110 }, fat: { target: 78, consumed: 41 } },
			weight_trend: { points: weight.slice(-30), change_7d: -0.3 },
			workouts_week: { done: 2, planned: 3, volume_kg: 8420 },
			habit_grid: { days: Array.from({ length: 35 }, (_, i) => ({ date: addDays(today, i - 34), completed: Math.floor(rnd() * 7), total: 6 })) },
			looks_score: { points: [{ date: addDays(today, -60), overall: 6.3 }, { date: addDays(today, -30), overall: 6.6 }, { date: today, overall: 6.8 }], latest: 6.8, potential: 8.1 }
		}
	})],
	['PUT', /^\/dashboard\/layout$/, (_, b) => b],
	['GET', /^\/plans\/active$/, () => ({ id: 'pl1', starts_on: today, ends_on: addDays(today, 28), summary: { headline: 'Lean out and calm skin', focus: ['skin', 'body'], notes: '' }, tasks })],
	['GET', /^\/nutrition\/targets$/, () => targets],
	['GET', /^\/nutrition\/day$/, (_, __, u) => ({ date: u.searchParams.get('date') ?? today, targets, totals: macros(1051, 58, 110, 41, 9), remaining: macros(1299, 92, 140, 37, 21), logs })],
	['GET', /^\/nutrition\/history$/, (_, __, u) => {
		const n = +(u.searchParams.get('days') ?? 30);
		return { days: Array.from({ length: n }, (_, i) => ({ date: addDays(today, i - n + 1), ...macros(Math.round(2000 + rnd() * 600), 130, 230, 70) })), average_kcal: 2290, weight: weight.slice(-n) };
	}],
	['POST', /^\/nutrition\/logs\/text$/, () => logs[0]],
	['POST', /^\/nutrition\/logs$/, () => logs[0]],
	['DELETE', /^\/nutrition\/logs\/(.+)$/, () => undefined],
	['GET', /^\/foods\/search$/, () => [
		{ id: 'f1', name: 'Rendang', local_name: 'Rendang daging', category: 'meat', kcal_per_100g: 195, protein_per_100g: 19, carbs_per_100g: 4.5, fat_per_100g: 11, fiber_per_100g: 1, default_serving_g: 90, serving_label: '1 piece' },
		{ id: 'f2', name: 'Steamed rice', local_name: 'Nasi putih', category: 'grain', kcal_per_100g: 130, protein_per_100g: 2.7, carbs_per_100g: 28.6, fat_per_100g: 0.3, fiber_per_100g: 0.4, default_serving_g: 150, serving_label: '1 cup' }
	]],
	['GET', /^\/nutrition\/meal-plan$/, () => ({ id: 'mp1', week_start: today, tips: ['Prep rice and protein on Sunday.'], days: [{ date: today, meals: [{ meal: 'lunch', name: 'Ayam bakar + nasi', description: 'Grilled chicken with rice and greens', items: [{ name: 'Ayam bakar', grams: 150 }], kcal: 640, protein_g: 45, carbs_g: 70, fat_g: 18 }] }] })],
	['POST', /^\/foodlens\/scans\/(.+)\/recalc$/, (_, b) => {
		const edits = (b as { items: T.FoodLensEdit[] }).items;
		const items = edits.filter((e) => !e.removed).map((e) => {
			const base = lensItems.find((i) => i.id === e.id) ?? lensItems[0];
			const k = e.grams / 100;
			const p = base.per_100g;
			return { ...base, id: e.id, name: e.name, grams: e.grams, box: e.box, nutrition: macros(p.kcal * k, p.protein_g * k, p.carbs_g * k, p.fat_g * k, p.fiber_g * k) };
		});
		return scanOf(items);
	}],
	['POST', /^\/foodlens\/scans\/(.+)\/items$/, (_, b) => ({ ...lensItems[4], id: `li${Date.now()}`, name: 'Kerupuk', box: (b as { box: T.Box }).box, estimated: true })],
	['POST', /^\/foodlens\/scans\/(.+)\/log$/, () => logs[1]],
	['GET', /^\/workout\/program$/, () => program],
	['POST', /^\/workout\/program\/generate$/, () => ({ job_id: 'j2' })],
	['POST', /^\/workout\/program\/days\/(.+)\/swap$/, () => program],
	['GET', /^\/exercises$/, () => [bench, lateral, pullup].map((e) => ({ ...e, description: 'Classic movement.', category: 'strength', secondary_muscles: ['triceps'], level: 'beginner', cues: ['Brace', 'Control the lowering'], contraindications: [] }))],
	['GET', /^\/exercises\/(.+)\/alternatives$/, () => [{ ...lateral, description: '', category: 'strength', secondary_muscles: [], level: 'beginner', cues: [], contraindications: [], similarity: 0.82 }]],
	['GET', /^\/workout\/sessions\/active$/, () => session ?? (localStorage.getItem('lm_mock_session') ? startSession() : Promise.reject(404))],
	['POST', /^\/workout\/sessions$/, () => startSession()],
	['POST', /^\/workout\/sessions\/(.+)\/sets$/, (_, b) => {
		const s = b as T.WorkoutSet;
		return { set: { ...s, id: `set${Date.now()}`, is_warmup: false }, pr: s.weight_kg >= 26 ? { metric: 'e1rm', value: 33 } : null };
	}],
	['DELETE', /^\/workout\/sets\/(.+)$/, () => undefined],
	['POST', /^\/workout\/sessions\/(.+)\/finish$/, () => { const s = session; session = null; return { session: s, summary: { duration_min: 48, volume_kg: 4210, sets: 14, prs: [{ exercise_name: 'Incline dumbbell press', metric: 'e1rm', value: 33 }], est_kcal: 310 } }; }],
	['GET', /^\/workout\/history$/, () => ({
		sessions: [{ id: 's0', date: addDays(today, -2), name: 'Pull', volume_kg: 5120, sets: 16 }, { id: 's-1', date: addDays(today, -4), name: 'Push', volume_kg: 4380, sets: 14 }],
		weekly: Array.from({ length: 8 }, (_, i) => ({ week_start: addDays(today, (i - 7) * 7), volume_kg: Math.round(9000 + rnd() * 5000), sessions: 3 }))
	})],
	['GET', /^\/workout\/prs$/, () => [{ exercise: bench, metric: 'e1rm', value: 33, achieved_at: now }, { exercise: pullup, metric: 'reps', value: 11, achieved_at: now }]],
	['GET', /^\/analyses$/, () => [{ id: 'a1', kind: 'face', status: 'succeeded', created_at: now, scores }]],
	['GET', /^\/analyses\/compare$/, () => ({ a: analysis, b: analysis, delta: { overall: 0.4, skin: 0.6 } })],
	['GET', /^\/analyses\/(.+)$/, () => analysis],
	['GET', /^\/progress\/overview$/, () => ({
		photos: [facePhoto, { ...facePhoto, id: 'ph-face2' }], analyses: [{ id: 'a1', created_at: now, scores }],
		metrics: weight.map((w) => ({ ...w, body_fat_pct: 18, waist_cm: 82 })),
		strength: [{ exercise: bench, points: Array.from({ length: 8 }, (_, i) => ({ date: addDays(today, (i - 7) * 7), e1rm: 28 + i * 0.7 })) }]
	})],
	['POST', /^\/progress\/metrics$/, () => undefined],
	['GET', /^\/skincare\/routine$/, () => ({
		skin_type: 'combination', concerns: ['redness', 'oiliness'],
		am: [{ order: 1, category: 'cleanser', name: 'Gentle gel cleanser', instructions: 'Lukewarm water, 30 s.', frequency: 'daily' }, { order: 2, category: 'sunscreen', name: 'SPF 50', instructions: 'Two finger lengths.', frequency: 'daily' }],
		pm: [{ order: 1, category: 'cleanser', name: 'Gentle gel cleanser', instructions: '', frequency: 'daily' }, { order: 2, category: 'treatment', name: 'Retinal 0.05%', instructions: 'Pea-sized.', frequency: '2-3x_week' }]
	})],
	['POST', /^\/skincare\/check-conflicts$/, () => ({ conflicts: [{ a: 'retinol', b: 'AHA', severity: 'high', reason: 'Both exfoliate; irritation risk.', advice: 'Use on alternate nights.' }] })],
	['GET', /^\/skincare\/products$/, () => [product]],
	['GET', /^\/skincare\/products\/(.+)\/dupes$/, () => [{ ...product, id: 'pr2', name: 'Niacinamide 10%', brand: 'Plainly', price_tier: 'low', similarity: 0.88 }]],
	['GET', /^\/skincare\/logs$/, () => [{ id: 'sl1', logged_on: today, condition: 4, notes: 'Less redness.', photo: facePhoto, annotations: [] }]],
	['POST', /^\/skincare\/logs$/, () => ({ id: 'sl2' })],
	['GET', /^\/hair\/recommendations$/, () => ({
		id: 'h1', created_at: now, hairline_note: null,
		routine: [{ title: 'Wash 3× a week', detail: 'Mild shampoo, conditioner on lengths.', frequency: '3x_week' }],
		styles: [{ hairstyle: { id: 'hs1', slug: 'textured-crop', name: 'Textured crop', description: 'Short, choppy top with a low fade.', face_shapes: ['oval'], hair_textures: ['straight', 'wavy'], lengths: ['short'], maintenance: 'low', tags: ['modern'] }, why: 'Adds height and balances a longer lower third.', fit_score: 8.6, styling: 'Matte clay, rough-dry forward.', barber_card: { summary: 'Textured crop, low skin fade', top: '2–3 cm, point cut for texture', sides: 'Low skin fade', back: 'Tapered', fade: 'Low', clipper_guard: '0 to 2', finish: 'Matte, natural', ask_for: 'Keep the fringe slightly uneven' } }]
	})],
	['GET', /^\/hair\/styles$/, () => []],
	['GET', /^\/memories$/, () => [{ id: 'm1', kind: 'preference', content: 'Prefers home workouts on weekdays', importance: 3, source: 'chat', created_at: now }, { id: 'm2', kind: 'constraint', content: 'Allergic to peanuts', importance: 5, source: 'onboarding', created_at: now }]],
	['GET', /^\/search$/, () => [{ kind: 'food_log', source_id: 'fl2', snippet: 'Nasi padang with rendang', occurred_at: now, score: 0.82 }]],
	['GET', /^\/coach\/conversations$/, () => [{ id: 'c1', title: 'Swapping bench press', updated_at: now }]],
	['POST', /^\/coach\/conversations$/, () => ({ id: 'c2' })],
	['GET', /^\/coach\/conversations\/(.+)\/messages$/, () => [
		{ id: 'msg1', role: 'user', text: 'The bench at my gym is always taken. Can I swap bench press?', displays: [], created_at: now },
		{ id: 'msg2', role: 'assistant', text: 'Sure. **Dumbbell floor press** hits the same muscles:\n\n- 3 × 8–10 at RPE 8\n- Start with 22 kg', displays: [{ kind: 'tool_call', tool_name: 'find_exercise_alternatives', data: { status: 'ok' } }, { kind: 'action', data: { action_id: 'ac1', kind: 'propose_workout_change', summary: 'Swap bench press for dumbbell floor press on Push day', payload: {}, status: 'pending' } }], created_at: now }
	]],
	['POST', /^\/coach\/actions\/(.+)$/, () => ({ status: 'applied', result: {} })],
	['GET', /^\/photos\/(.+)$/, () => facePhoto]
];

function sse(events: [string, unknown][], delay = 350): Response {
	const enc = new TextEncoder();
	const body = new ReadableStream({
		async start(c) {
			for (const [e, d] of events) {
				await new Promise((r) => setTimeout(r, delay));
				c.enqueue(enc.encode(`event: ${e}\ndata: ${JSON.stringify(d)}\n\n`));
			}
			c.close();
		}
	});
	return new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } });
}

export async function mockFetch(path: string, method: string, body: unknown): Promise<Response> {
	const url = new URL(path, 'http://mock');
	const p = url.pathname.replace(/^\/api/, '');
	if (method === 'POST' && p === '/foodlens/scans') {
		return sse([
			['progress', { stage: 'detecting', message: 'Detecting items…' }],
			['progress', { stage: 'matching', message: 'Matching nutrition…' }],
			['done', { scan: scanOf(lensItems) }]
		], 900);
	}
	if (method === 'POST' && /^\/coach\/conversations\/.+\/messages$/.test(p)) {
		const words = 'Here is a quick plan for today: **eat 140 g protein**, keep the deficit around 400 kcal, and do your Push day.'.split(' ');
		return sse([
			['run_started', { run_id: 'r1' }],
			['tool_started', { tool_use_id: 'tu1', name: 'get_today_tasks', label: 'Checking today…' }],
			['tool_finished', { tool_use_id: 'tu1', name: 'get_today_tasks', status: 'ok' }],
			...words.map((w) => ['text_delta', { text: `${w} ` }] as [string, unknown]),
			['action_proposed', { action_id: 'ac2', kind: 'propose_plan_change', summary: 'Move Push day to Thursday', payload: { from: 'Tue', to: 'Thu' } }],
			['card', { kind: 'food_scan', data: scanOf(lensItems) }],
			['message_done', { message_id: 'msg9', run_id: 'r1', status: 'ok' }]
		], 90);
	}
	for (const [m, re, h] of routes) {
		const match = m === method ? p.match(re) : null;
		if (!match) continue;
		await new Promise((r) => setTimeout(r, 250));
		try {
			const data = await h(match, body, url);
			return data === undefined ? new Response(null, { status: 204 }) : Response.json(data);
		} catch {
			return Response.json({ error: { code: 'not_found', message: 'Not found' } }, { status: 404 });
		}
	}
	return Response.json({ error: { code: 'not_found', message: `mock: no route for ${method} ${p}` } }, { status: 404 });
}
