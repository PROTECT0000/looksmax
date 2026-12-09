// Local-date helpers. The API uses YYYY-MM-DD in the user's local calendar.

export function isoDate(d: Date = new Date()): string {
	const y = d.getFullYear();
	const m = String(d.getMonth() + 1).padStart(2, '0');
	const day = String(d.getDate()).padStart(2, '0');
	return `${y}-${m}-${day}`;
}

export function addDays(date: string, n: number): string {
	const d = new Date(`${date}T00:00:00`);
	d.setDate(d.getDate() + n);
	return isoDate(d);
}

export function daysBetween(a: string, b: string): number {
	return Math.round((new Date(`${b}T00:00:00`).getTime() - new Date(`${a}T00:00:00`).getTime()) / 86400000);
}

/** Range keys used by SegmentedControl on charts. */
export type RangeKey = '1w' | '1m' | '3m' | '6m' | '1y' | 'all';
export const rangeDays: Record<RangeKey, number> = { '1w': 7, '1m': 30, '3m': 90, '6m': 180, '1y': 365, all: 3650 };
