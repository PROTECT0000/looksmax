// Global toast queue. Render <Toast /> once (root layout) and call toast.show() anywhere.
export type ToastKind = 'info' | 'success' | 'error' | 'xp';
export interface ToastItem {
	id: number;
	message: string;
	kind: ToastKind;
	action?: { label: string; run: () => void };
}

class Toasts {
	items = $state<ToastItem[]>([]);
	private n = 0;

	show(message: string, opts: { kind?: ToastKind; action?: ToastItem['action']; ms?: number } = {}) {
		const id = ++this.n;
		this.items = [...this.items.slice(-2), { id, message, kind: opts.kind ?? 'info', action: opts.action }];
		setTimeout(() => this.dismiss(id), opts.ms ?? (opts.action ? 5000 : 2600));
		return id;
	}

	success(message: string, action?: ToastItem['action']) {
		return this.show(message, { kind: 'success', action });
	}

	error(message: string) {
		return this.show(message, { kind: 'error', ms: 4000 });
	}

	dismiss(id: number) {
		this.items = this.items.filter((t) => t.id !== id);
	}
}

export const toast = new Toasts();
