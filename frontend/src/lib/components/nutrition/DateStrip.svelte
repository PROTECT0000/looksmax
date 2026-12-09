<script lang="ts">
	// Horizontal strip of the last `days` days ending today; the selected day is a filled pill.
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { addDays, isoDate } from '#lib/util/date.js';

	let { value = $bindable(isoDate()), days = 14, label }: { value?: string; days?: number; label: string } = $props();

	const today = isoDate();
	const list = $derived(Array.from({ length: days }, (_, i) => addDays(today, i - days + 1)));
	let scroller: HTMLDivElement | undefined = $state();

	$effect(() => {
		scroller?.scrollTo({ left: scroller.scrollWidth });
	});
</script>

<div bind:this={scroller} class="no-scrollbar -mx-4 flex snap-x gap-1.5 overflow-x-auto px-4 py-1" role="radiogroup" aria-label={label}>
	{#each list as d (d)}
		{@const on = d === value}
		<button
			type="button"
			role="radio"
			aria-checked={on}
			aria-label={d === today ? t('common.today') : fmtDate(d, { weekday: 'long', day: 'numeric', month: 'long' })}
			class="flex h-16 w-12 shrink-0 snap-end flex-col items-center justify-center gap-1 rounded-2xl transition-colors {on
				? 'bg-inverse text-inverse-text'
				: 'bg-surface text-text active:bg-surface-2'}"
			onclick={() => (value = d)}
		>
			<span class="text-[11px] font-medium {on ? 'opacity-70' : 'text-muted'}">{fmtDate(d, { weekday: 'narrow' })}</span>
			<span class="num text-[17px] font-semibold">{fmtDate(d, { day: 'numeric' })}</span>
			{#if d === today}<span class="-mt-0.5 size-1 rounded-full {on ? 'bg-inverse-text' : 'bg-text'}" aria-hidden="true"></span>{/if}
		</button>
	{/each}
</div>
