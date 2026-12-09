// Chart data helpers.

export interface TrendPoint {
	date: string;
	/** Raw daily value, drawn as a dot. */
	value?: number | null;
	/** Smoothed value, drawn as the line (falls back to value). */
	trend?: number | null;
	/** Optional range band around the line. */
	lo?: number | null;
	hi?: number | null;
}

/** Trailing moving average over the last n defined values. */
export function movingAverage(values: (number | null | undefined)[], n = 7): (number | null)[] {
	return values.map((_, i) => {
		const win = values.slice(Math.max(0, i - n + 1), i + 1).filter((v): v is number => typeof v === 'number');
		return win.length ? win.reduce((a, b) => a + b, 0) / win.length : null;
	});
}

/** Adds a band of the rolling min/max of raw values around each point (window n). */
export function rollingBand(points: TrendPoint[], n = 7): TrendPoint[] {
	return points.map((p, i) => {
		const win = points
			.slice(Math.max(0, i - Math.floor(n / 2)), i + Math.ceil(n / 2))
			.map((q) => q.value)
			.filter((v): v is number => typeof v === 'number');
		if (!win.length) return p;
		return { ...p, lo: Math.min(...win), hi: Math.max(...win) };
	});
}

/** Keeps points within the last `days` days of the latest point. */
export function lastDays<T extends { date: string }>(points: T[], days: number): T[] {
	if (!points.length) return points;
	const end = new Date(`${points[points.length - 1].date.slice(0, 10)}T00:00:00`).getTime();
	const start = end - (days - 1) * 86400000;
	return points.filter((p) => new Date(`${p.date.slice(0, 10)}T00:00:00`).getTime() >= start);
}
