// Onboarding helpers: save a step, read prefilled values defensively, format API validation errors.
import { api, ApiError } from '#lib/api/client.js';

export interface StepResponse {
	step: number;
	data: Record<string, unknown>;
}

export type OnNext = (res: StepResponse) => void;

export function saveStep(n: number, body: unknown) {
	return api.put<StepResponse>(`/onboarding/steps/${n}`, body);
}

/** Reads the first defined value among dotted paths, e.g. pick(data, 'skin.answers', 'answers'). */
export function pick(data: Record<string, unknown> | undefined, ...paths: string[]): unknown {
	for (const p of paths) {
		let cur: unknown = data;
		for (const k of p.split('.')) {
			if (cur && typeof cur === 'object' && k in (cur as Record<string, unknown>)) cur = (cur as Record<string, unknown>)[k];
			else {
				cur = undefined;
				break;
			}
		}
		if (cur !== undefined && cur !== null) return cur;
	}
	return undefined;
}

export function str<T extends string>(v: unknown, fallback: T): T {
	return typeof v === 'string' && v ? (v as T) : fallback;
}
export function numOr(v: unknown, fallback: number): number {
	return typeof v === 'number' && Number.isFinite(v) ? v : fallback;
}
export function boolOr(v: unknown, fallback: boolean): boolean {
	return typeof v === 'boolean' ? v : fallback;
}
export function arr<T = string>(v: unknown): T[] {
	return Array.isArray(v) ? (v as T[]) : [];
}

/** Message for a failed save, including field details from 422 responses when present. */
export function saveError(e: unknown, fallback: string): string {
	if (!(e instanceof ApiError)) return fallback;
	const d = e.details;
	const parts: string[] = [];
	if (d && typeof d === 'object') {
		const entries = Array.isArray(d) ? d.map((x, i) => [String(i), x] as const) : Object.entries(d as Record<string, unknown>);
		for (const [, v] of entries) {
			if (typeof v === 'string') parts.push(v);
			else if (v && typeof v === 'object' && 'message' in v) parts.push(String((v as { message: unknown }).message));
		}
	}
	if (parts.length) return parts.join(' · ');
	return e.status < 500 && e.message ? e.message : fallback;
}

/** Age in whole years on a YYYY-MM-DD birth date. */
export function ageOn(birth: string, now = new Date()): number {
	const b = new Date(`${birth}T00:00:00`);
	if (Number.isNaN(b.getTime())) return NaN;
	let age = now.getFullYear() - b.getFullYear();
	const m = now.getMonth() - b.getMonth();
	if (m < 0 || (m === 0 && now.getDate() < b.getDate())) age--;
	return age;
}
