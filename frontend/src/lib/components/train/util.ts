// Train helpers and option lists (values are API enums; labels come from i18n).
import type { Equipment, ExerciseRef } from '#lib/api/types.js';

export const GOALS = ['fat_loss', 'aesthetic', 'recomposition', 'strength', 'posture'] as const;
export const EQUIPMENT: Equipment[] = ['gym', 'dumbbells', 'barbell', 'kettlebell', 'bands', 'pullup_bar', 'bench', 'none'];
export const MUSCLES = ['chest', 'back', 'shoulders', 'biceps', 'triceps', 'quads', 'hamstrings', 'glutes', 'calves', 'core', 'neck'] as const;

export function list(v: string[] | string | null | undefined): string[] {
	if (!v) return [];
	return Array.isArray(v) ? v : [v];
}

/** "1:05" or "12:03" or "1:02:09" */
export function clock(totalSec: number): string {
	const s = Math.max(0, Math.round(totalSec));
	const h = Math.floor(s / 3600);
	const m = Math.floor((s % 3600) / 60);
	const ss = String(s % 60).padStart(2, '0');
	return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

export function repRange(min: number, max: number): string {
	return min === max ? `${min}` : `${min}–${max}`;
}

export function muscles(ref: ExerciseRef): string {
	return list(ref.primary_muscles).join(', ');
}
