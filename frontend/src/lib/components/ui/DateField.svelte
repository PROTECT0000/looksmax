<script lang="ts">
	/*
	 * Form field that shows a formatted date and opens the wheel picker.
	 * mode="sheet" opens DatePickerSheet; mode="inline" expands the wheel under the field
	 * (use inline inside another bottom sheet to avoid stacking sheets).
	 */
	import { CalendarDays } from '@lucide/svelte';
	import DatePickerSheet from './DatePickerSheet.svelte';
	import DateWheel from './DateWheel.svelte';
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';

	let {
		value = $bindable(''),
		label,
		id,
		min = '1920-01-01',
		max = '2100-12-31',
		fallback,
		placeholder,
		mode = 'sheet',
		invalid = false
	}: {
		value?: string;
		label: string;
		id?: string;
		min?: string;
		max?: string;
		fallback?: string;
		placeholder?: string;
		mode?: 'sheet' | 'inline';
		invalid?: boolean;
	} = $props();

	let open = $state(false);
	let inlineDraft = $state('');

	function toggle() {
		if (mode === 'sheet') {
			open = true;
			return;
		}
		if (!open) {
			const start = value || fallback || isoDate();
			inlineDraft = start < min ? min : start > max ? max : start;
			value = inlineDraft;
		}
		open = !open;
	}

	$effect(() => {
		if (mode === 'inline' && open && inlineDraft && inlineDraft !== value) value = inlineDraft;
	});
</script>

<button
	{id}
	type="button"
	class="field flex items-center justify-between gap-3 text-left {invalid ? 'ring-2 ring-negative/60' : ''} {mode === 'inline' && open ? 'ring-2 ring-border' : ''}"
	aria-haspopup={mode === 'sheet' ? 'dialog' : undefined}
	aria-expanded={open}
	aria-label="{label}: {value ? fmtDate(value, { day: 'numeric', month: 'long', year: 'numeric' }) : (placeholder ?? t('common.pick_date'))}"
	onclick={toggle}
>
	<span class="num {value ? '' : 'text-subtle'}">
		{value ? fmtDate(value, { day: 'numeric', month: 'long', year: 'numeric' }) : (placeholder ?? t('common.pick_date'))}
	</span>
	<CalendarDays size={18} class="shrink-0 text-muted" />
</button>

{#if mode === 'sheet'}
	<DatePickerSheet bind:open bind:value title={label} {min} {max} {fallback} />
{:else if open}
	<div class="mt-2 rounded-2xl bg-surface py-2">
		<DateWheel bind:value={inlineDraft} {min} {max} />
	</div>
{/if}
