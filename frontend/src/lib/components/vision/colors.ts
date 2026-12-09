// Category → color for overlay shapes. Shared by VisionOverlay and the item lists next to it.
export const overlayColors: Record<string, string> = {
	food: 'var(--lm-data)',
	thirds: 'var(--lm-trend)',
	fifths: 'var(--lm-trend)',
	outline: 'var(--lm-trend)',
	landmark: '#ffffff',
	acne: 'var(--lm-carbs)',
	redness: 'var(--lm-energy)',
	pigmentation: 'var(--lm-fat)',
	under_eye: 'var(--lm-trend)',
	ok: 'var(--lm-positive)',
	watch: 'var(--lm-warning)',
	conflict: 'var(--lm-negative)',
	estimated: 'var(--lm-fat)'
};

export function overlayColor(category: string | undefined, custom?: Record<string, string>): string {
	if (!category) return 'var(--lm-data)';
	return custom?.[category] ?? overlayColors[category] ?? 'var(--lm-data)';
}

/** Bounding box (normalized) of any annotation shape: [x1, y1, x2, y2]. */
export function bbox(coords: number[]): [number, number, number, number] {
	const xs = coords.filter((_, i) => i % 2 === 0);
	const ys = coords.filter((_, i) => i % 2 === 1);
	return [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)];
}
