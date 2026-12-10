// Hands a coach-prepared meal (FoodDraft) to the Nutrition screen, which opens it for review before saving.
import type { FoodDraft } from '#lib/api/types.js';

const KEY = 'looksmax.food_draft';

export function stashDraft(d: FoodDraft) {
	sessionStorage.setItem(KEY, JSON.stringify(d));
}

/** Returns the stashed draft once and clears it. */
export function takeDraft(): FoodDraft | null {
	const raw = sessionStorage.getItem(KEY);
	sessionStorage.removeItem(KEY);
	if (!raw) return null;
	try {
		const d = JSON.parse(raw) as FoodDraft;
		return Array.isArray(d.items) && d.items.length ? d : null;
	} catch {
		return null;
	}
}
