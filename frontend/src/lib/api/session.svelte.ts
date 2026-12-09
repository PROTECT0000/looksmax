// Reactive session state shared across the app.
import { api, onSessionChange, refreshSession, setAccessToken } from './client';
import type { TokenResponse, User } from './types';
import { setLocale } from '#lib/i18n/i18n.svelte.js';

class Session {
	user = $state<User | null>(null);
	ready = $state(false);

	constructor() {
		onSessionChange((t) => this.apply(t));
	}

	private apply(t: TokenResponse | null) {
		this.user = t?.user ?? null;
		if (t?.user) setLocale(t.user.locale);
	}

	/** Restores the session from the refresh cookie once per page load. */
	async init() {
		if (this.ready) return;
		await refreshSession();
		this.ready = true;
	}

	async login(email: string, password: string) {
		const t = await api.post<TokenResponse>('/auth/login', { email, password });
		setAccessToken(t.access_token);
		this.apply(t);
	}

	async register(email: string, password: string, display_name: string, locale: string) {
		const t = await api.post<TokenResponse>('/auth/register', { email, password, display_name, locale });
		setAccessToken(t.access_token);
		this.apply(t);
	}

	async reloadUser() {
		this.user = await api.get<User>('/me');
	}

	async logout() {
		await api.post('/auth/logout').catch(() => {});
		setAccessToken(null);
		this.user = null;
	}
}

export const session = new Session();
