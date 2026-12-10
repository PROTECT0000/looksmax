<script lang="ts">
	// Review a meal the coach prepared (FoodDraft): adjust grams, drop items, pick the meal, then save it to the log.
	import { Minus, Plus, Trash2 } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import { api } from '#lib/api/client.js';
	import { errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import type { FoodDraft, FoodLog, Macros, Meal } from '#lib/api/types.js';
	import { MEALS, sumMacros } from './util.js';

	let {
		open = $bindable(false),
		draft,
		onlogged
	}: { open?: boolean; draft: FoodDraft | null; onlogged?: (log: FoodLog) => void } = $props();

	type Row = FoodDraft['items'][number] & { origGrams: number };
	let rows = $state<Row[]>([]);
	let meal = $state<Meal>('lunch');
	let saving = $state(false);

	// Reset the editor whenever a new draft arrives.
	$effect(() => {
		if (!draft) return;
		rows = draft.items.map((i) => ({ ...i, origGrams: i.grams }));
		meal = draft.meal;
	});

	const STEP = 10;
	function setGrams(i: number, g: number) {
		rows[i].grams = Math.max(1, Math.min(2000, Math.round(g)));
	}
	function remove(i: number) {
		rows = rows.filter((_, k) => k !== i);
	}

	/** Nutrition for the edited grams, scaled from the coach's numbers (computed by the backend for origGrams). */
	function scaled(r: Row): Macros {
		const f = r.origGrams > 0 ? r.grams / r.origGrams : 1;
		const n = r.nutrition;
		return {
			...n,
			kcal: n.kcal * f,
			protein_g: n.protein_g * f,
			carbs_g: n.carbs_g * f,
			fat_g: n.fat_g * f,
			fiber_g: n.fiber_g * f
		};
	}
	const totals = $derived(sumMacros(rows.map(scaled)));

	async function save() {
		if (!draft || !rows.length) return;
		saving = true;
		try {
			const log = await api.post<FoodLog>('/nutrition/logs', {
				meal,
				date: draft.date,
				items: rows.map((r) => ({ food_id: r.food_id, name: r.name, grams: r.grams }))
			});
			toast.success(t('nutrition.logged_items', { n: log.items.length, kcal: fmt(log.totals.kcal) }));
			open = false;
			onlogged?.(log);
		} catch (e) {
			toast.error(errorMessage(e, t('common.error')));
		} finally {
			saving = false;
		}
	}
</script>

<BottomSheet
	bind:open
	title={t('nutrition.draft_title')}
	description={draft ? t('nutrition.draft_sub', { date: fmtDate(draft.date, { weekday: 'long', day: 'numeric', month: 'long' }) }) : undefined}
>
	<div class="flex flex-col gap-4 pt-1">
		<ul class="flex flex-col divide-y divide-border">
			{#each rows as r, i (i)}
				<li class="flex flex-col gap-2 py-3">
					<div class="flex items-center gap-2">
						<span class="min-w-0 flex-1 truncate text-[15px] font-medium">{r.name}</span>
						{#if r.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
						<span class="num text-[15px] font-semibold">{fmt(scaled(r).kcal)}<span class="ml-0.5 text-xs font-medium text-muted">{t('unit.kcal')}</span></span>
					</div>
					<div class="flex items-center gap-2">
						<button
							type="button"
							class="grid size-9 place-items-center rounded-full bg-surface-2 active:bg-surface-3"
							aria-label={t('nutrition.draft_less', { name: r.name })}
							onclick={() => setGrams(i, r.grams - STEP)}><Minus size={16} /></button
						>
						<label class="flex items-center gap-1">
							<input
								class="field num h-9 w-20 px-2 text-center"
								type="number"
								inputmode="numeric"
								min="1"
								max="2000"
								value={r.grams}
								aria-label={t('nutrition.draft_grams', { name: r.name })}
								onchange={(e) => setGrams(i, Number((e.currentTarget as HTMLInputElement).value) || r.grams)}
							/>
							<span class="text-[13px] text-muted">g</span>
						</label>
						<button
							type="button"
							class="grid size-9 place-items-center rounded-full bg-surface-2 active:bg-surface-3"
							aria-label={t('nutrition.draft_more', { name: r.name })}
							onclick={() => setGrams(i, r.grams + STEP)}><Plus size={16} /></button
						>
						<span class="num flex-1 text-right text-[12px] text-muted">
							{t('macro.p')} {fmt(scaled(r).protein_g)} · {t('macro.c')} {fmt(scaled(r).carbs_g)} · {t('macro.f')} {fmt(scaled(r).fat_g)}
						</span>
						<button
							type="button"
							class="grid size-9 place-items-center rounded-full text-muted active:bg-surface-2"
							aria-label={t('nutrition.draft_remove', { name: r.name })}
							onclick={() => remove(i)}><Trash2 size={16} /></button
						>
					</div>
				</li>
			{:else}
				<li class="py-3 text-sm text-muted">{t('nutrition.draft_empty')}</li>
			{/each}
		</ul>
		<div class="flex items-baseline justify-between rounded-2xl bg-surface-2 px-4 py-3">
			<span class="text-[13px] font-medium text-muted">{t('nutrition.draft_total')}</span>
			<span class="num text-lg font-semibold">{fmt(totals.kcal)}<span class="ml-1 text-xs font-medium text-muted">{t('unit.kcal')}</span></span>
		</div>
		<ChoiceChips label={t('nutrition.meal')} size="sm" options={MEALS.map((m) => ({ value: m, label: t(`meal.${m}`) }))} bind:value={meal} />
	</div>
	{#snippet footer()}
		<Button block loading={saving} disabled={!rows.length} onclick={save}>{t('nutrition.draft_save')}</Button>
	{/snippet}
</BottomSheet>
