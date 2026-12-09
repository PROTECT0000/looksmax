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
