<script lang="ts">
	// Staged progress for long AI jobs: a list of stages with done / active / upcoming states.
	import { Check } from '@lucide/svelte';
	import ProgressBar from './ProgressBar.svelte';
	import ErrorState from './ErrorState.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { JobRunner } from '#lib/api/job.svelte.js';

	let {
		job,
		stages,
		title,
		onretry
	}: {
		job: JobRunner<unknown>;
		stages: { key: string; label: string }[];
		title?: string;
		onretry?: () => void;
	} = $props();

	const activeIdx = $derived.by(() => {
		if (job.status === 'done') return stages.length;
		const i = stages.findIndex((s) => s.key === job.stage);
		return i < 0 ? 0 : i;
	});
	const pct = $derived(
		typeof job.percent === 'number' && job.percent > 0 ? job.percent / 100 : (activeIdx + 0.5) / Math.max(1, stages.length)
	);
</script>

{#if job.status === 'error'}
	<ErrorState error={job.error} message={t('common.job_failed')} {onretry} />
{:else}
	<div class="flex flex-col gap-6" aria-live="polite">
		{#if title}<h2 class="text-2xl font-semibold tracking-tight">{title}</h2>{/if}
		<ProgressBar value={pct} label={title ?? t('common.working')} />
		<ol class="flex flex-col gap-1">
			{#each stages as s, i (s.key)}
				{@const state = i < activeIdx ? 'done' : i === activeIdx ? 'active' : 'todo'}
				<li class="flex min-h-11 items-center gap-3" aria-current={state === 'active' ? 'step' : undefined}>
					<span
						class="grid size-7 shrink-0 place-items-center rounded-full transition-colors {state === 'done'
							? 'bg-inverse text-inverse-text'
							: state === 'active'
								? 'bg-surface-3'
								: 'bg-surface-2'}"
					>
						{#if state === 'done'}
							<Check size={15} strokeWidth={3} />
						{:else if state === 'active'}
							<span class="size-3.5 animate-spin rounded-full border-2 border-text border-t-transparent"></span>
						{/if}
					</span>
					<span class="text-[15px] {state === 'todo' ? 'text-subtle' : state === 'active' ? 'font-semibold' : 'text-muted'}">{s.label}</span>
				</li>
			{/each}
		</ol>
		{#if job.message}<p class="text-sm text-muted">{job.message}</p>{/if}
	</div>
{/if}
