<script lang="ts">
	// Describe a meal in words ("2 tusuk sate + lontong"); the backend parses and matches it to the catalog.
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import { api } from '#lib/api/client.js';
	import { errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import type { FoodLog, Meal } from '#lib/api/types.js';
	import { MEALS } from './util.js';

	let {
		open = $bindable(false),
		date,
		meal = $bindable('lunch'),
		onlogged
	}: { open?: boolean; date: string; meal?: Meal; onlogged?: (log: FoodLog) => void } = $props();

	let text = $state('');
	let busy = $state(false);
	let error = $state('');

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!text.trim()) return;
		busy = true;
		error = '';
		try {
			const log = await api.post<FoodLog>('/nutrition/logs/text', { text: text.trim(), meal, date });
			toast.success(t('nutrition.logged_items', { n: log.items.length, kcal: fmt(log.totals.kcal) }));
			text = '';
			open = false;
			onlogged?.(log);
		} catch (err) {
			error = errorMessage(err, t('nutrition.text_failed'));
		} finally {
			busy = false;
		}
	}
</script>

<BottomSheet bind:open title={t('nutrition.text_title')} description={t('nutrition.text_sub')}>
	<form id="text-log-form" class="flex flex-col gap-4 pt-1" onsubmit={submit}>
		<textarea
			class="field min-h-28 text-[17px]"
			rows="3"
			placeholder={t('nutrition.text_placeholder')}
			aria-label={t('nutrition.text_title')}
			bind:value={text}
			maxlength="500"
		></textarea>
		<ChoiceChips label={t('nutrition.meal')} size="sm" options={MEALS.map((m) => ({ value: m, label: t(`meal.${m}`) }))} bind:value={meal} />
		{#if error}<p class="text-sm text-negative" role="alert">{error}</p>{/if}
	</form>
	{#snippet footer()}
		<Button type="submit" form="text-log-form" block loading={busy} disabled={!text.trim()}>{t('nutrition.text_submit')}</Button>
	{/snippet}
</BottomSheet>
