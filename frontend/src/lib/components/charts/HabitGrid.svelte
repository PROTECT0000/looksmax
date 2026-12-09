<script lang="ts">
	// Heatmap of daily completion: columns are weekdays (Mon..Sun), rows are weeks. One hue, opacity steps.
	import { fmtDate, t, toDate } from '#lib/i18n/i18n.svelte.js';
	import type { HabitDay } from '#lib/api/types.js';
	import { isoDate } from '#lib/util/date.js';

	let {
		days,
		label,
		color = 'var(--lm-data)',
		class: cls = ''
	}: { days: HabitDay[]; label: string; color?: string; class?: string } = $props();

	const today = isoDate();
	const sorted = $derived([...days].sort((a, b) => a.date.localeCompare(b.date)));
	const lead = $derived(sorted.length ? (toDate(sorted[0].date).getDay() + 6) % 7 : 0);
	const cells = $derived([...Array(lead).fill(null), ...sorted] as (HabitDay | null)[]);
	const weekdays = $derived(
		Array.from({ length: 7 }, (_, i) => fmtDate(new Date(2024, 0, 1 + i), { weekday: 'narrow' }))
	);
	const fully = $derived(sorted.filter((d) => d.total > 0 && d.completed >= d.total).length);
	let picked = $state<HabitDay | null>(null);

	function level(d: HabitDay) {
		if (!d.total || !d.completed) return 0;
		const r = d.completed / d.total;
		return r >= 1 ? 4 : r >= 0.66 ? 3 : r >= 0.33 ? 2 : 1;
	}
	const mix = [0, 28, 50, 75, 100];
	function fill(l: number) {
		return l === 0 ? 'var(--lm-surface-2)' : `color-mix(in oklab, ${color} ${mix[l]}%, var(--lm-surface-2))`;
	}
</script>

<div class={cls}>
	<div class="grid grid-cols-[repeat(7,minmax(0,34px))] justify-between gap-y-1.5" role="grid" aria-label={t('chart.habit_summary', { label, done: fully, days: sorted.length })}>
		{#each weekdays as w, i (i)}
			<div class="pb-0.5 text-center text-[11px] font-medium text-muted" aria-hidden="true">{w}</div>
		{/each}
		{#each cells as c, i (c?.date ?? `lead-${i}`)}
			{#if c}
				<button
					type="button"
					class="aspect-square rounded-[7px] transition-transform active:scale-90 {c.date === today ? 'ring-2 ring-text ring-offset-2 ring-offset-surface' : ''}"
					style:background={fill(level(c))}
					aria-label={t('chart.habit_cell', { date: fmtDate(c.date, { weekday: 'long', day: 'numeric', month: 'short' }), completed: c.completed, total: c.total })}
					title={t('chart.habit_cell', { date: fmtDate(c.date), completed: c.completed, total: c.total })}
					onclick={() => (picked = picked?.date === c.date ? null : c)}
				></button>
			{:else}
				<div></div>
			{/if}
		{/each}
	</div>
	<div class="mt-3 flex items-center justify-between text-[11px] text-muted">
		<span class="num min-h-4">
			{#if picked}{t('chart.habit_cell', { date: fmtDate(picked.date, { weekday: 'short', day: 'numeric', month: 'short' }), completed: picked.completed, total: picked.total })}{/if}
		</span>
		<span class="flex items-center gap-1" aria-hidden="true">
			{t('chart.less')}
			{#each [0, 1, 2, 3, 4] as l (l)}<span class="size-2.5 rounded-[3px]" style:background={fill(l)}></span>{/each}
			{t('chart.more')}
		</span>
	</div>
</div>
