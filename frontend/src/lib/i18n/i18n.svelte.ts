// Minimal i18n: flat dotted keys, {param} interpolation, English fallback.
// Add keys to BOTH en.ts and id.ts. Source code and keys are English; only values are translated.
import { en } from './en';
import { id } from './id';
import type { Locale } from '#lib/api/types.js';

const dictionaries: Record<Locale, Record<string, string>> = { en, id };

let current = $state<Locale>(detect());

function detect(): Locale {
	try {
		const saved = localStorage.getItem('lm_locale');
		if (saved === 'en' || saved === 'id') return saved;
		return navigator.language.toLowerCase().startsWith('id') ? 'id' : 'en';
	} catch {
		return 'en';
	}
}

export function setLocale(l: Locale) {
	current = l;
	try {
		localStorage.setItem('lm_locale', l);
		document.documentElement.lang = l;
	} catch {}
}

export function locale(): Locale {
	return current;
}

/** Translate a key. Reactive inside components because it reads $state. */
export function t(key: string, params?: Record<string, string | number>): string {
	let s = dictionaries[current][key] ?? dictionaries.en[key] ?? key;
	if (params) for (const [k, v] of Object.entries(params)) s = s.replaceAll(`{${k}}`, String(v));
	return s;
}

/** Locale-aware number formatting with tabular output in the UI. */
export function fmt(n: number, digits = 0): string {
	return new Intl.NumberFormat(current === 'id' ? 'id-ID' : 'en-US', {
		maximumFractionDigits: digits,
		minimumFractionDigits: digits
	}).format(n);
}

/** True when the key exists in the current (or fallback) dictionary. */
export function has(key: string): boolean {
	return key in dictionaries[current] || key in dictionaries.en;
}

/** Translate with a fallback string used when the key is missing (e.g. dynamic enum values from the API). */
export function tOr(key: string, fallback: string, params?: Record<string, string | number>): string {
	return has(key) ? t(key, params) : fallback;
}

function intlLocale() {
	return current === 'id' ? 'id-ID' : 'en-US';
}

/** Parse a YYYY-MM-DD date (local midnight) or an RFC3339 timestamp. */
export function toDate(d: string | Date): Date {
	if (d instanceof Date) return d;
	return /^\d{4}-\d{2}-\d{2}$/.test(d) ? new Date(`${d}T00:00:00`) : new Date(d);
}

/** Locale-aware date formatting. */
export function fmtDate(d: string | Date, opts: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short' }): string {
	return new Intl.DateTimeFormat(intlLocale(), opts).format(toDate(d));
}

/** Short time, e.g. 07:30. */
export function fmtTime(d: string | Date): string {
	return new Intl.DateTimeFormat(intlLocale(), { hour: '2-digit', minute: '2-digit' }).format(toDate(d));
}

/** Compact number (1.2K) for axes and tiles. */
export function fmtCompact(n: number): string {
	return new Intl.NumberFormat(intlLocale(), { notation: 'compact', maximumFractionDigits: 1 }).format(n);
}

/** "2 hours ago" style relative time. */
export function fmtRelative(d: string | Date): string {
	const diff = (toDate(d).getTime() - Date.now()) / 1000;
	const rtf = new Intl.RelativeTimeFormat(intlLocale(), { numeric: 'auto' });
	const abs = Math.abs(diff);
	if (abs < 60) return rtf.format(Math.round(diff), 'second');
	if (abs < 3600) return rtf.format(Math.round(diff / 60), 'minute');
	if (abs < 86400) return rtf.format(Math.round(diff / 3600), 'hour');
	if (abs < 86400 * 30) return rtf.format(Math.round(diff / 86400), 'day');
	return fmtDate(d, { day: 'numeric', month: 'short', year: 'numeric' });
}
