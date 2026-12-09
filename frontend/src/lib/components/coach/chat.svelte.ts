// Chat state for one coach conversation: loads history, streams agent events (SSE) into message blocks.
import { api, postSSE, ApiError } from '#lib/api/client.js';
import type { ChatMessage, Display, Photo } from '#lib/api/types.js';

export interface ToolBlock {
	type: 'tool';
	id: string;
	name: string;
	label: string;
	status: 'running' | 'ok' | 'error';
}
export interface ActionBlock {
	type: 'action';
	action_id: string;
	kind: string;
	summary: string;
	payload: unknown;
	status: string;
	result?: unknown;
}
export interface CardBlock {
	type: 'card';
	kind: string;
	data: unknown;
}
export interface UndoBlock {
	type: 'undo';
	kind: string;
	target_id: string;
	label: string;
	done: boolean;
}
export interface SourcesBlock {
	type: 'sources';
	/** cited = the answer cited these; otherwise they are the top results the coach searched. */
	cited: boolean;
	items: { title: string; url: string }[];
}
export type Block =
	| { type: 'text'; text: string }
	| SourcesBlock
	| ToolBlock
	| ActionBlock
	| CardBlock
	| UndoBlock
	| { type: 'safety'; categories: string[] }
	| { type: 'error'; message: string; code?: string };

export interface UIMessage {
	key: string;
	id?: string;
	role: 'user' | 'assistant';
	text: string;
	photos: { url: string }[];
	blocks: Block[];
	created_at: string;
	streaming?: boolean;
	stopped?: boolean;
	/** Request to resend when an assistant turn failed. */
	retry?: { text: string; photo_ids: string[] };
}

type Rec = Record<string, unknown>;
const str = (v: unknown, d = '') => (typeof v === 'string' ? v : d);

let seq = 0;
const nextKey = () => `m${++seq}`;

/** Converts a Display (persisted or attached to tool_finished) into a block. */
export function displayToBlock(d: Display): Block | null {
	const data = (d.data ?? {}) as Rec;
	switch (d.kind) {
		case 'tool_call':
			return {
				type: 'tool',
				id: d.tool_use_id ?? str(data.tool_use_id, nextKey()),
				name: d.tool_name ?? str(data.name),
				label: str(data.label),
				status: str(data.status) === 'error' ? 'error' : 'ok'
			};
		case 'action':
			return {
				type: 'action',
				action_id: str(data.action_id ?? data.id),
				kind: str(data.kind),
				summary: str(data.summary),
				payload: data.payload,
				status: str(data.status, 'pending'),
				result: data.result
			};
		case 'card':
			return { type: 'card', kind: str(data.kind), data: data.data ?? data };
		case 'undo':
			return {
				type: 'undo',
				kind: str(data.kind),
				target_id: str(data.target_id),
				label: str(data.label ?? data.summary),
				done: Boolean(data.undone)
			};
		case 'sources':
		case 'search_results':
			return { type: 'sources', cited: d.kind === 'sources', items: toSources(d.data) };
		default:
			// web_search displays are already represented by their tool chip.
			return null;
	}
}

function toSources(v: unknown): { title: string; url: string }[] {
	if (!Array.isArray(v)) return [];
	return v.flatMap((x) => (x && typeof x === 'object' && typeof (x as Rec).url === 'string' ? [{ title: str((x as Rec).title), url: str((x as Rec).url) }] : []));
}

function fromHistory(m: ChatMessage): UIMessage {
	const blocks: Block[] = [];
	const displays = m.displays ?? [];
	for (const d of displays) if (d.kind === 'tool_call') blocks.push(displayToBlock(d)!);
	if (m.text) blocks.push({ type: 'text', text: m.text });
	for (const d of displays) {
		if (d.kind === 'tool_call') continue;
		const b = displayToBlock(d);
		if (b) blocks.push(b);
	}
	return {
		key: nextKey(),
		id: m.id,
		role: m.role,
		text: m.text,
		photos: (m.photos ?? []).map((p: Photo) => ({ url: p.url })),
		blocks,
		created_at: m.created_at
	};
}

export class Chat {
	/** Instant mode: fast low-effort answers without tool calls. Remembered across sessions. */
	instant = $state(typeof localStorage !== 'undefined' && localStorage.getItem('lm_coach_instant') === '1');
	setInstant(on: boolean) {
		this.instant = on;
		try {
			localStorage.setItem('lm_coach_instant', on ? '1' : '0');
		} catch {
			/* private mode */
		}
	}
	messages = $state<UIMessage[]>([]);
	loading = $state(true);
	loadError = $state<unknown>(null);
	streaming = $state(false);
	private controller: AbortController | null = null;

	/** Called once a draft chat ("new") gets its real conversation id on the first send. */
	onCreated?: (id: string) => void;

	constructor(public id: string) {}

	/** A draft chat has no conversation on the server yet. */
	get isDraft() {
		return this.id === 'new' || this.id === '';
	}

	async load() {
		if (this.isDraft) {
			this.messages = [];
			this.loading = false;
			return;
		}
		this.loading = true;
		this.loadError = null;
		try {
			const list = await api.get<ChatMessage[]>(`/coach/conversations/${this.id}/messages`);
			this.messages = (list ?? []).map(fromHistory);
		} catch (e) {
			this.loadError = e;
		} finally {
			this.loading = false;
		}
	}

	stop() {
		this.controller?.abort();
	}

	async send(text: string, photo_ids: string[] = [], previews: { url: string }[] = []) {
		if (this.streaming) return;
		const now = new Date().toISOString();
		this.messages.push({ key: nextKey(), role: 'user', text, photos: previews, blocks: [{ type: 'text', text }], created_at: now });
		this.messages.push({ key: nextKey(), role: 'assistant', text: '', photos: [], blocks: [], created_at: now, streaming: true });
		const msg = this.messages[this.messages.length - 1];
		this.streaming = true;
		this.controller = new AbortController();
		try {
			if (this.isDraft) {
				const { id } = await api.post<{ id: string }>('/coach/conversations');
				this.id = id;
				this.onCreated?.(id);
			}
			await postSSE(
				`/coach/conversations/${this.id}/messages`,
				{ text, photo_ids, mode: this.instant ? 'instant' : undefined },
				(event, data) => this.apply(msg, event, (data ?? {}) as Rec),
				this.controller.signal
			);
			if (msg.blocks.some((b) => b.type === 'error')) msg.retry = { text, photo_ids };
		} catch (e) {
			if (e instanceof DOMException && e.name === 'AbortError') {
				msg.stopped = true;
			} else {
				msg.blocks.push({ type: 'error', message: e instanceof ApiError ? e.message : '', code: e instanceof ApiError ? e.code : undefined });
				msg.retry = { text, photo_ids };
			}
		} finally {
			msg.streaming = false;
			for (const b of msg.blocks) if (b.type === 'tool' && b.status === 'running') b.status = 'ok';
			this.streaming = false;
			this.controller = null;
		}
	}

	/** Removes a failed exchange and sends it again. */
	async retry(msg: UIMessage) {
		if (!msg.retry) return;
		const idx = this.messages.indexOf(msg);
		const user = idx > 0 ? this.messages[idx - 1] : null;
		const { text, photo_ids } = msg.retry;
		this.messages.splice(user?.role === 'user' ? idx - 1 : idx, user?.role === 'user' ? 2 : 1);
		await this.send(text, photo_ids, user?.photos ?? []);
	}

	private apply(msg: UIMessage, event: string, d: Rec) {
		const last = msg.blocks[msg.blocks.length - 1];
		switch (event) {
			case 'text_delta': {
				const chunk = str(d.text);
				if (last?.type === 'text') last.text += chunk;
				else msg.blocks.push({ type: 'text', text: chunk });
				msg.text += chunk;
				break;
			}
			case 'tool_started':
				msg.blocks.push({ type: 'tool', id: str(d.tool_use_id, nextKey()), name: str(d.name), label: str(d.label), status: 'running' });
				break;
			case 'tool_finished': {
				const tb = msg.blocks.find((b): b is ToolBlock => b.type === 'tool' && b.id === d.tool_use_id);
				const failed = /error|fail/i.test(str(d.status));
				if (tb) tb.status = failed ? 'error' : 'ok';
				const disp = d.display as Display | undefined;
				// Cards arrive separately as a `card` event; adding the tool's card display too would show it twice.
				if (disp && typeof disp === 'object' && 'kind' in disp && disp.kind !== 'tool_call' && disp.kind !== 'card') {
					const b = displayToBlock(disp);
					if (b) msg.blocks.push(b);
				}
				break;
			}
			case 'action_proposed':
				msg.blocks.push({
					type: 'action',
					action_id: str(d.action_id),
					kind: str(d.kind),
					summary: str(d.summary),
					payload: d.payload,
					status: 'pending'
				});
				break;
			case 'card':
				if (d.kind === 'sources' || d.kind === 'search_results')
					msg.blocks.push({ type: 'sources', cited: d.kind === 'sources', items: toSources(d.data) });
				else msg.blocks.push({ type: 'card', kind: str(d.kind), data: d.data });
				break;
			case 'safety':
				msg.blocks.unshift({ type: 'safety', categories: Array.isArray(d.categories) ? (d.categories as string[]) : [] });
				break;
			case 'message_done':
				if (d.message_id) msg.id = str(d.message_id);
				if (/error|fail/i.test(str(d.status))) msg.blocks.push({ type: 'error', message: '' });
				break;
			case 'error':
				msg.blocks.push({ type: 'error', message: str(d.message), code: str(d.code) });
				break;
		}
	}
}
