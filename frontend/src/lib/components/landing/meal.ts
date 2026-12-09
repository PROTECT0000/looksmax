// Placeholder meal for the landing page mocks (hero phone + Food Lens demo), drawn on the AI-generated
// photo in static/landing/meal.webp. Boxes are normalized [x1, y1, x2, y2]; per100 = kcal, protein, carbs, fat.

export const mealPhoto = { src: '/landing/meal.webp', width: 900, height: 900 };

export type MealItem = {
	id: string;
	/** i18n key of the item name. */
	name: string;
	box: number[];
	grams: number;
	per100: [number, number, number, number];
	estimated?: boolean;
};

export const mealItems: MealItem[] = [
	{ id: 'nasi', name: 'landing.food_nasi', box: [0.27, 0.4, 0.68, 0.81], grams: 200, per100: [168, 6.3, 22.5, 6.4] },
	{ id: 'egg', name: 'landing.food_egg', box: [0.405, 0.455, 0.625, 0.69], grams: 60, per100: [196, 13.6, 0.8, 15.3] },
	{ id: 'krupuk', name: 'landing.food_krupuk', box: [0.465, 0.31, 0.77, 0.665], grams: 15, per100: [500, 6, 62, 25] },
	{ id: 'veg', name: 'landing.food_veg', box: [0.19, 0.32, 0.47, 0.585], grams: 70, per100: [17, 0.8, 3.6, 0.2] },
	{ id: 'tea', name: 'landing.food_tea', box: [0.69, 0.035, 0.92, 0.355], grams: 300, per100: [36, 0, 9, 0] },
	{ id: 'sambal', name: 'landing.food_sambal', box: [0.86, 0.255, 0.995, 0.41], grams: 15, per100: [90, 1.5, 8, 6], estimated: true }
];

export const itemKcal = (i: MealItem) => (i.per100[0] * i.grams) / 100;
export const itemMacro = (i: MealItem, k: 1 | 2 | 3) => (i.per100[k] * i.grams) / 100;

export function mealTotals(items: MealItem[]) {
	return {
		kcal: items.reduce((a, i) => a + itemKcal(i), 0),
		p: items.reduce((a, i) => a + itemMacro(i, 1), 0),
		c: items.reduce((a, i) => a + itemMacro(i, 2), 0),
		f: items.reduce((a, i) => a + itemMacro(i, 3), 0)
	};
}
