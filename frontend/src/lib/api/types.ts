// Shared API types. Keep in sync with backend JSON (snake_case on the wire).

export type Locale = 'en' | 'id';

export interface User {
	id: string;
	email: string;
	display_name: string;
	locale: Locale;
	onboarding_step: number;
	onboarding_completed_at: string | null;
	created_at: string;
}

export interface TokenResponse {
	access_token: string;
	expires_at: string;
	user: User;
}

export interface ApiErrorBody {
	error: { code: string; message: string; details?: unknown };
}

/** Normalized 0..1 coordinates relative to the analysis image (see backend internal/ai/vision). */
export interface Annotation {
	id: string;
	kind: 'box' | 'point' | 'line' | 'polygon';
	label: string;
	category?: string;
	coords: number[];
	confidence?: number;
	payload?: unknown;
}

export interface Job<T = unknown> {
	id: string;
	kind: string;
	status: 'queued' | 'running' | 'succeeded' | 'failed';
	progress?: { stage?: string; message?: string; percent?: number } | null;
	result?: T | null;
	error?: string | null;
}

/** Agent SSE events (backend internal/agent EventType). */
export type AgentEvent =
	| { type: 'run_started'; data: { run_id: string } }
	| { type: 'text_delta'; data: { text: string } }
	| { type: 'tool_started'; data: { tool_use_id: string; name: string; label: string } }
	| { type: 'tool_finished'; data: { tool_use_id: string; name: string; status: string; display?: unknown } }
	| { type: 'action_proposed'; data: { action_id: string; kind: string; summary: string; payload: unknown } }
	| { type: 'card'; data: { kind: string; data: unknown } }
	| { type: 'safety'; data: { categories: string[] } }
	| { type: 'message_done'; data: { message_id?: string; run_id: string; status: string } }
	| { type: 'error'; data: { code?: string; message: string } };
