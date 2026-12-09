// Nutrition helpers shared by the day view, search sheet and Food Lens.
import type { Food, Macros, Meal, Targets } from '#lib/api/types.js';

export const MEALS: Meal[] = ['breakfast', 'lunch', 'dinner', 'snack'];

/** Default meal for "now" (local time). */
export function mealForNow(d: Date = new Date()): Meal {
	const h = d.getHours();
	if (h >= 4 && h < 11) return 'breakfast';
	if (h >= 11 && h < 16) return 'lunch';
	if (h >= 16 && h < 22) return 'dinner';
	return 'snack';
}

export const emptyMacros = (): Macros => ({ kcal: 0, protein_g: 0, carbs_g: 0, fat_g: 0, fiber_g: 0, sugar_g: 0, sodium_mg: 0 });

/** Optional nutrient (sugar, sodium): null when unknown. */
const known = (v: number | null | undefined): v is number => typeof v === 'number' && Number.isFinite(v);

/** Scale per-100g macros to a portion. Unknown sugar/sodium stay unknown. */
export function scaleMacros(per100: Macros, grams: number): Macros {
	const f = grams / 100;
	return {
		kcal: per100.kcal * f,
		protein_g: per100.protein_g * f,
		carbs_g: per100.carbs_g * f,
		fat_g: per100.fat_g * f,
		fiber_g: per100.fiber_g * f,
		sugar_g: known(per100.sugar_g) ? per100.sugar_g * f : null,
		sodium_mg: known(per100.sodium_mg) ? per100.sodium_mg * f : null
	};
}

export function foodPer100(f: Food): Macros {
	return {
		kcal: f.kcal_per_100g,
		protein_g: f.protein_per_100g,
		carbs_g: f.carbs_per_100g,
		fat_g: f.fat_per_100g,
		fiber_g: f.fiber_per_100g,
		sugar_g: f.sugar_per_100g ?? null,
		sodium_mg: f.sodium_mg_per_100g ?? null
	};
}

/** Like the API: unknown sugar/sodium values are skipped; all unknown stays unknown; an empty list sums to 0. */
function sumOpt(list: (number | null | undefined)[]): number | null {
	if (list.length === 0) return 0;
	const vals = list.filter(known);
	return vals.length ? vals.reduce((a, v) => a + v, 0) : null;
}

export function sumMacros(list: Macros[]): Macros {
	return {
		kcal: list.reduce((a, m) => a + (m.kcal || 0), 0),
		protein_g: list.reduce((a, m) => a + (m.protein_g || 0), 0),
		carbs_g: list.reduce((a, m) => a + (m.carbs_g || 0), 0),
		fat_g: list.reduce((a, m) => a + (m.fat_g || 0), 0),
		fiber_g: list.reduce((a, m) => a + (m.fiber_g || 0), 0),
		sugar_g: sumOpt(list.map((m) => m.sugar_g)),
		sodium_mg: sumOpt(list.map((m) => m.sodium_mg))
	};
}

// ---------------------------------------------------------------------------
// Sugar and sodium are limits (stay under), never goals.
// ---------------------------------------------------------------------------

/** WHO daily upper limits; used when the API response predates the limit fields. */
export const DAILY_LIMITS = { sugar: 50, sodium: 2000 } as const;
/** One item (or one meal) above these is flagged as high. */
export const ITEM_HIGH = { sugar: 25, sodium: 800 } as const;
/** Share of a limit from which the day view shows the warning color. */
export const NEAR_LIMIT = 0.8;

export type LimitKind = 'sugar' | 'sodium';
export type LimitState = 'unknown' | 'ok' | 'near' | 'over';

export function limitsOf(t: Targets | null | undefined): { sugar: number; sodium: number } {
	return { sugar: t?.sugar_limit_g || DAILY_LIMITS.sugar, sodium: t?.sodium_limit_mg || DAILY_LIMITS.sodium };
}

export function nutrientValue(m: Macros | null | undefined, kind: LimitKind): number | null {
	const v = kind === 'sugar' ? m?.sugar_g : m?.sodium_mg;
	return known(v) ? v : null;
}

export function limitState(value: number | null, limit: number): LimitState {
	if (value === null) return 'unknown';
	if (value > limit) return 'over';
	if (value >= limit * NEAR_LIMIT) return 'near';
	return 'ok';
}

/** True when one item (or meal) is high in the nutrient. */
export function isHigh(value: number | null, kind: LimitKind): boolean {
	return value !== null && value > ITEM_HIGH[kind];
}

export const NUTRIENT_UNIT: Record<LimitKind, string> = { sugar: 'g', sodium: 'mg' };
