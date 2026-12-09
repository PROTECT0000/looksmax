// Fetch wrapper: attaches the in-memory access token, refreshes it once on 401 via the httpOnly cookie.
import type { ApiErrorBody, TokenResponse } from './types';

export class ApiError extends Error {
	constructor(
		public status: number,
		public code: string,
		message: string,
		public details?: unknown
	) {
		super(message);
	}
}

let accessToken: string | null = null;
let refreshing: Promise<TokenResponse | null> | null = null;
const listeners = new Set<(t: TokenResponse | null) => void>();

export function setAccessToken(token: string | null) {
	accessToken = token;
}

export function getAccessToken() {
	return accessToken;
}

/** Notified whenever a refresh succeeds (new user/token) or fails (null = signed out). */
export function onSessionChange(fn: (t: TokenResponse | null) => void) {
	listeners.add(fn);
	return () => listeners.delete(fn);
}

export async function refreshSession(): Promise<TokenResponse | null> {
	if (!refreshing) {
		refreshing = (async () => {
			try {
				const res =
					import.meta.env.VITE_MOCK === '1'
						? await (await import('./mock.js')).mockFetch('/auth/refresh', 'POST', undefined)
						: await fetch('/api/auth/refresh', { method: 'POST', credentials: 'include' });
				if (!res.ok) {
					accessToken = null;
					listeners.forEach((l) => l(null));
					return null;
				}
				const body = (await res.json()) as TokenResponse;
				accessToken = body.access_token;
				listeners.forEach((l) => l(body));
				return body;
			} finally {
				queueMicrotask(() => (refreshing = null));
			}
		})();
	}
	return refreshing;
}

type Opts = Omit<RequestInit, 'body'> & { body?: unknown; query?: Record<string, string | number | boolean | undefined> };

async function raw(path: string, opts: Opts = {}, retry = true): Promise<Response> {
	const headers = new Headers(opts.headers);
	let body: BodyInit | undefined;
	if (opts.body instanceof FormData || opts.body instanceof Blob) {
		body = opts.body;
	} else if (opts.body !== undefined) {
		headers.set('Content-Type', 'application/json');
		body = JSON.stringify(opts.body);
	}
	if (accessToken) headers.set('Authorization', `Bearer ${accessToken}`);
	if (import.meta.env.VITE_MOCK === '1') {
		// Dev-only mock backend (see mock.ts). Statically false in production builds, so it is tree-shaken.
		const { mockFetch } = await import('./mock.js');
		const q = opts.query ? `?${new URLSearchParams(Object.entries(opts.query).filter(([, v]) => v !== undefined).map(([k, v]) => [k, String(v)]))}` : '';
		return mockFetch(`${path}${q}`, opts.method ?? 'GET', opts.body);
	}
	let url = path.startsWith('/api') ? path : `/api${path}`;
	if (opts.query) {
		const q = new URLSearchParams();
		for (const [k, v] of Object.entries(opts.query)) if (v !== undefined) q.set(k, String(v));
		const s = q.toString();
		if (s) url += `?${s}`;
	}
	const res = await fetch(url, { ...opts, headers, body, credentials: 'include' });
	if (res.status === 401 && retry && !url.startsWith('/api/auth/')) {
		const s = await refreshSession();
		if (s) return raw(path, opts, false);
	}
	return res;
}

async function parse<T>(res: Response): Promise<T> {
	if (res.status === 204) return undefined as T;
	const text = await res.text();
	const data = text ? JSON.parse(text) : undefined;
	if (!res.ok) {
		const err = (data as ApiErrorBody | undefined)?.error;
		throw new ApiError(res.status, err?.code ?? 'http_error', err?.message ?? res.statusText, err?.details);
	}
	return data as T;
}

export const api = {
	get: <T>(path: string, opts?: Opts) => raw(path, { ...opts, method: 'GET' }).then(parse<T>),
	post: <T>(path: string, body?: unknown, opts?: Opts) => raw(path, { ...opts, method: 'POST', body }).then(parse<T>),
	put: <T>(path: string, body?: unknown, opts?: Opts) => raw(path, { ...opts, method: 'PUT', body }).then(parse<T>),
	patch: <T>(path: string, body?: unknown, opts?: Opts) => raw(path, { ...opts, method: 'PATCH', body }).then(parse<T>),
	del: <T>(path: string, opts?: Opts) => raw(path, { ...opts, method: 'DELETE' }).then(parse<T>),
	/** Upload a file as multipart/form-data. */
	upload: <T>(path: string, form: FormData) => raw(path, { method: 'POST', body: form }).then(parse<T>),
	raw
};

/**
 * POST a request and consume a Server-Sent Events response (used by agent chat and Food Lens progress).
 * Returns when the stream ends; abort with the signal.
 */
export async function postSSE(
	path: string,
	body: unknown,
	onEvent: (event: string, data: unknown) => void,
	signal?: AbortSignal
): Promise<void> {
	const res = await raw(path, { method: 'POST', body, signal, headers: { Accept: 'text/event-stream' } });
	if (!res.ok || !res.body) await parse(res);
	const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
	let buf = '';
	for (;;) {
		const { value, done } = await reader.read();
		if (done) break;
		buf += value;
		let idx: number;
		while ((idx = buf.indexOf('\n\n')) >= 0) {
			const chunk = buf.slice(0, idx);
			buf = buf.slice(idx + 2);
			let event = 'message';
			let data = '';
			for (const line of chunk.split('\n')) {
				if (line.startsWith('event: ')) event = line.slice(7);
				else if (line.startsWith('data: ')) data += line.slice(6);
			}
			if (data) onEvent(event, JSON.parse(data));
		}
	}
}

/** Poll a background job until it finishes. */
export async function waitForJob<T>(
	jobId: string,
	onProgress?: (p: { stage?: string; message?: string; percent?: number } | null | undefined) => void,
	intervalMs = 1500
): Promise<T> {
	for (;;) {
		const job = await api.get<import('./types').Job<T>>(`/jobs/${jobId}`);
		onProgress?.(job.progress);
		if (job.status === 'succeeded') return job.result as T;
		if (job.status === 'failed') throw new ApiError(500, 'job_failed', job.error ?? 'job failed');
		await new Promise((r) => setTimeout(r, intervalMs));
	}
}
