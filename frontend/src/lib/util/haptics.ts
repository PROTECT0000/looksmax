// Haptic-like feedback. navigator.vibrate is a no-op on iOS Safari; visual feedback always accompanies it.
export function haptic(pattern: number | number[] = 10) {
	try {
		if (typeof navigator !== 'undefined' && 'vibrate' in navigator) navigator.vibrate(pattern);
	} catch {
		/* unsupported */
	}
}

export function prefersReducedMotion(): boolean {
	return typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/** Debounce a function; returns the wrapped function with a cancel() method. */
export function debounce<A extends unknown[]>(fn: (...args: A) => void, ms: number) {
	let timer: ReturnType<typeof setTimeout> | null = null;
	const wrapped = (...args: A) => {
		if (timer) clearTimeout(timer);
		timer = setTimeout(() => fn(...args), ms);
	};
	wrapped.cancel = () => timer && clearTimeout(timer);
	return wrapped;
}
