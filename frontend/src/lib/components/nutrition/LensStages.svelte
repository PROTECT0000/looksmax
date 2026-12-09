<script lang="ts">
	// Staged progress for a Food Lens scan (SSE progress events): detecting → matching → done.
	import { Check } from '@lucide/svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { stage, message = '' }: { stage: string; message?: string } = $props();

	const keys = ['detecting', 'matching', 'done'];
	const idx = $derived(Math.max(0, keys.indexOf(stage)));
</script>

<div class="flex flex-col gap-4" aria-live="polite">
	<ProgressBar value={(idx + 0.6) / keys.length} label={t('lens.scanning')} />
	<ol class="flex flex-col gap-1">
		{#each keys as k, i (k)}
			{@const state = i < idx ? 'done' : i === idx ? 'active' : 'todo'}
			<li class="flex min-h-10 items-center gap-3" aria-current={state === 'active' ? 'step' : undefined}>
				<span
					class="grid size-7 shrink-0 place-items-center rounded-full {state === 'done' ? 'bg-inverse text-inverse-text' : state === 'active' ? 'bg-surface-3' : 'bg-surface-2'}"
				>
					{#if state === 'done'}
						<Check size={15} strokeWidth={3} />
					{:else if state === 'active'}
						<span class="size-3.5 animate-spin rounded-full border-2 border-text border-t-transparent"></span>
					{/if}
				</span>
				<span class="text-[15px] {state === 'todo' ? 'text-subtle' : state === 'active' ? 'font-semibold' : 'text-muted'}">{t(`lens.stage_${k}`)}</span>
			</li>
		{/each}
	</ol>
	{#if message}<p class="text-sm text-muted">{message}</p>{/if}
</div>
