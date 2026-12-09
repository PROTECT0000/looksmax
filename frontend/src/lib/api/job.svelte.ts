// Reactive wrapper around waitForJob for staged progress screens.
import { waitForJob } from './client.js';
import type { JobRef } from './types.js';

export type JobStatus = 'idle' | 'running' | 'done' | 'error';

export class JobRunner<T> {
	status = $state<JobStatus>('idle');
	stage = $state<string | undefined>(undefined);
	message = $state<string | undefined>(undefined);
	percent = $state<number | undefined>(undefined);
	result = $state<T | undefined>(undefined);
	error = $state<unknown>(null);
	/** Stages seen so far, in order (to mark earlier stages done even if the server skips some). */
	seen = $state<string[]>([]);

	async run(start: () => Promise<JobRef>): Promise<T | undefined> {
		this.status = 'running';
		this.error = null;
		this.stage = undefined;
		this.percent = 0;
		this.seen = [];
		try {
			const { job_id } = await start();
			const r = await waitForJob<T>(job_id, (p) => {
				if (!p) return;
				if (p.stage && p.stage !== this.stage) {
					this.stage = p.stage;
					if (!this.seen.includes(p.stage)) this.seen = [...this.seen, p.stage];
				}
				this.message = p.message;
				if (typeof p.percent === 'number') this.percent = p.percent;
			});
			this.result = r;
			this.percent = 100;
			this.status = 'done';
			return r;
		} catch (e) {
			this.error = e;
			this.status = 'error';
			return undefined;
		}
	}

	reset() {
		this.status = 'idle';
		this.stage = undefined;
		this.result = undefined;
		this.error = null;
	}
}
