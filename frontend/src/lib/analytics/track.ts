// Batched client analytics. Only allowlisted event names are accepted by the backend; never put PII in props.
import { api, getAccessToken } from '#lib/api/client.js';

type Ev = { name: string; props?: Record<string, string | number | boolean>; occurred_at: string };

const queue: Ev[] = [];
let timer: ReturnType<typeof setTimeout> | null = null;
const sessionId = (() => {
	try {
		let s = sessionStorage.getItem('lm_sid');
		if (!s) sessionStorage.setItem('lm_sid', (s = crypto.randomUUID()));
		return s;
	} catch {
		return 'unknown';
	}
})();

export function track(name: string, props?: Ev['props']) {
	queue.push({ name, props, occurred_at: new Date().toISOString() });
	if (!timer) timer = setTimeout(flush, 5000);
}

export async function flush() {
	timer = null;
	if (!queue.length || !getAccessToken()) return;
	const events = queue.splice(0, queue.length);
	await api.post('/events', { session_id: sessionId, events }).catch(() => {});
}

if (typeof window !== 'undefined') {
	addEventListener('visibilitychange', () => document.visibilityState === 'hidden' && flush());
}
