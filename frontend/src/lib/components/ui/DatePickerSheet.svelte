<script lang="ts">
	// Bottom sheet with an iOS-style date wheel. Edits a draft; "Done" commits, closing without Done discards.
	import BottomSheet from './BottomSheet.svelte';
	import Button from './Button.svelte';
	import DateWheel from './DateWheel.svelte';
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';
	import { haptic } from '#lib/util/haptics.js';

	let {
		open = $bindable(false),
		value = $bindable(''),
		title,
		min = '1920-01-01',
		max = '2100-12-31',
		/** Initial wheel position when value is empty. */
		fallback,
		showToday = true,
		onchange
	}: {
		open?: boolean;
		value?: string;
		title?: string;
		min?: string;
		max?: string;
		fallback?: string;
		showToday?: boolean;
		onchange?: (value: string) => void;
	} = $props();

	const clamp = (s: string) => (s < min ? min : s > max ? max : s);
	let draft = $state(isoDate());
	$effect.pre(() => {
		if (open) draft = clamp(value || fallback || isoDate());
	});

	const today = isoDate();
	const todayAllowed = $derived(today >= min && today <= max);

	function done() {
		value = draft;
		onchange?.(draft);
		haptic(10);
		open = false;
	}
</script>

<BottomSheet bind:open title={title ?? t('common.pick_date')}>
	<p class="num mb-3 text-center text-[15px] font-medium text-muted">{fmtDate(draft, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</p>
	{#if open}
		<DateWheel bind:value={draft} {min} {max} />
	{/if}
	{#snippet footer()}
		<div class="flex gap-2">
			{#if showToday && todayAllowed}
				<Button variant="secondary" class="flex-1" onclick={() => (draft = today)}>{t('common.today')}</Button>
			{/if}
			<Button class="flex-1" onclick={done}>{t('common.done')}</Button>
		</div>
	{/snippet}
</BottomSheet>
