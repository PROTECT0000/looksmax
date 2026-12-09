// Small async-state helper for screens: loading / error / notFound / data with reload().
// Usage: const day = resource(() => api.get<NutritionDay>('/nutrition/day', { query: { date } }));
// Call day.load() inside $effect (it re-runs when reactive values read by the fetcher change).
import { ApiError } from './client.js';

export class Resource<T> {
	data = $state<T | undefined>(undefined);
	error = $state<unknown>(null);
	loading = $state(false);
	notFound = $state(false);
	private seq = 0;

	constructor(private fetcher: () => Promise<T>) {}

	/** Fetches; keeps the previous data while refetching (no layout jump). */
	async load(): Promise<T | undefined> {
		const id = ++this.seq;
		this.loading = true;
		this.error = null;
		try {
			const v = await this.fetcher();
			if (id !== this.seq) return this.data;
			this.data = v;
			this.notFound = false;
			return v;
		} catch (e) {
			if (id !== this.seq) return this.data;
			if (e instanceof ApiError && e.status === 404) {
				this.notFound = true;
				this.data = undefined;
			} else {
				this.error = e;
			}
			return undefined;
		} finally {
			if (id === this.seq) this.loading = false;
		}
	}

	/** True only for the first load (no data yet): show skeletons. */
	get initial() {
		return this.loading && this.data === undefined && !this.notFound;
	}

	set(v: T) {
		this.data = v;
	}
}

export function resource<T>(fetcher: () => Promise<T>) {
	return new Resource<T>(fetcher);
}

/** Human message for an unknown error. */
export function errorMessage(e: unknown, fallback: string): string {
	if (typeof navigator !== 'undefined' && !navigator.onLine) return fallback;
	if (e instanceof ApiError && e.message && e.status < 500) return e.message;
	return fallback;
}
