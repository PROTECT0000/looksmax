// Placeholder time series shared by the landing hero phones and the feature cards.
import { movingAverage, rollingBand, type TrendPoint } from '#lib/components/charts/util.js';
import { addDays, isoDate } from '#lib/util/date.js';

function rng(seed: number) {
	return () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;
}

/** 90 days of a slow cut from ~78.6 kg with daily water noise, smoothed trend and a 7-day range band. */
export function weightSeries(): TrendPoint[] {
	const r = rng(11);
	const start = addDays(isoDate(), -89);
	const raw = Array.from({ length: 90 }, (_, i) => 78.6 - i * 0.037 + (r() - 0.5) * 1.1 + Math.sin(i / 6) * 0.25);
	const trend = movingAverage(raw, 10);
	return rollingBand(
		raw.map((v, i) => ({ date: addDays(start, i), value: Math.round(v * 10) / 10, trend: trend[i] })),
		7
	);
}

/** Weekly overall face score over 12 weeks. */
export const faceScores = [7.5, 7.5, 7.6, 7.6, 7.7, 7.7, 7.8, 7.8, 7.9, 8.0, 8.0, 8.1];
