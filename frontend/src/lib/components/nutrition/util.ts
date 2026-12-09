// Nutrition helpers shared by the day view, search sheet and Food Lens.
import type { Food, Macros, Meal } from '#lib/api/types.js';

export const MEALS: Meal[] = ['breakfast', 'lunch', 'dinner', 'snack'];

/** Default meal for "now" (local time). */
export function mealForNow(d: Date = new Date()): Meal {
	const h = d.getHours();
	if (h >= 4 && h < 11) return 'breakfast';
	if (h >= 11 && h < 16) return 'lunch';
	if (h >= 16 && h < 22) return 'dinner';
	return 'snack';
}

export const emptyMacros = (): Macros => ({ kcal: 0, protein_g: 0, carbs_g: 0, fat_g: 0, fiber_g: 0 });

/** Scale per-100g macros to a portion. */
export function scaleMacros(per100: Macros, grams: number): Macros {
	const f = grams / 100;
	return {
		kcal: per100.kcal * f,
		protein_g: per100.protein_g * f,
		carbs_g: per100.carbs_g * f,
		fat_g: per100.fat_g * f,
		fiber_g: per100.fiber_g * f
	};
}

export function foodPer100(f: Food): Macros {
	return {
		kcal: f.kcal_per_100g,
		protein_g: f.protein_per_100g,
		carbs_g: f.carbs_per_100g,
		fat_g: f.fat_per_100g,
		fiber_g: f.fiber_per_100g
	};
}

export function sumMacros(list: Macros[]): Macros {
	return list.reduce(
		(a, m) => ({
			kcal: a.kcal + (m.kcal || 0),
			protein_g: a.protein_g + (m.protein_g || 0),
			carbs_g: a.carbs_g + (m.carbs_g || 0),
			fat_g: a.fat_g + (m.fat_g || 0),
			fiber_g: a.fiber_g + (m.fiber_g || 0)
		}),
		emptyMacros()
	);
}
