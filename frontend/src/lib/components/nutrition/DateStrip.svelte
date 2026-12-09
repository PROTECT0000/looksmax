<script lang="ts">
	/*
	 * Horizontal strip of days ending today; the selected day is a filled pill.
	 * The month label above it opens the wheel date picker to jump to any earlier day;
	 * the strip then extends back far enough to include the picked day.
	 */
	import { ChevronDown } from '@lucide/svelte';
	import DatePickerSheet from '#lib/components/ui/DatePickerSheet.svelte';
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { addDays, daysBetween, isoDate } from '#lib/util/date.js';

	let {
		value = $bindable(isoDate()),
		days = 14,
		label,
		min = '2015-01-01'
	}: { value?: string; days?: number; label: string; min?: string } = $props();

	const today = isoDate();
	const count = $derived(Math.max(days, daysBetween(value, today) + 4));
	const list = $derived(Array.from({ length: count }, (_, i) => addDays(today, i - count + 1)));
	let scroller: HTMLDivElement | undefined = $state();
	let pickerOpen = $state(false);

	// Keep the selected day in view (today sits at the right edge by default).
	$effect(() => {
		void list;
		const el = scroller?.querySelector<HTMLElement>(`[data-day="${value}"]`);
		if (!scroller || !el) return;
		if (value === today) scroller.scrollTo({ left: scroller.scrollWidth });
		else el.scrollIntoView({ inline: 'center', block: 'nearest' });
	});
</script>

<div class="mb-2 flex items-center justify-between">
	<button
		type="button"
		class="-ml-1 flex min-h-11 items-center gap-1 rounded-full px-1 text-[15px] font-semibold active:opacity-60"
		aria-haspopup="dialog"
		aria-label={t('common.jump_to_date')}
		onclick={() => (pickerOpen = true)}
	>
		{fmtDate(value, { month: 'long', year: 'numeric' })}
		<ChevronDown size={16} class="text-muted" />
	</button>
	{#if value !== today}
		<button type="button" class="min-h-11 px-1 text-[13px] font-semibold text-muted active:opacity-60" onclick={() => (value = today)}>
			{t('common.today')}
		</button>
	{/if}
</div>

<div bind:this={scroller} class="no-scrollbar -mx-4 flex snap-x gap-1.5 overflow-x-auto px-4 py-1" role="radiogroup" aria-label={label}>
	{#each list as d (d)}
		{@const on = d === value}
		<button
			type="button"
			role="radio"
			data-day={d}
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

<DatePickerSheet bind:open={pickerOpen} bind:value {min} max={today} title={t('common.jump_to_date')} />
