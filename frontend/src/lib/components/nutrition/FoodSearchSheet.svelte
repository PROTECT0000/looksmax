<script lang="ts">
	// Search the food catalog, pick a food, set the serving with a slider (live macros), add to a meal.
	import { ChevronLeft, Search } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Slider from '#lib/components/ui/Slider.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import { api } from '#lib/api/client.js';
	import { errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';
	import type { Food, FoodLog, Meal } from '#lib/api/types.js';
	import { MEALS, foodPer100, scaleMacros } from './util.js';

	let {
		open = $bindable(false),
		date,
		meal = $bindable('lunch'),
		onlogged
	}: { open?: boolean; date: string; meal?: Meal; onlogged?: (log: FoodLog) => void } = $props();

	let q = $state('');
	let results = $state<Food[]>([]);
	let searching = $state(false);
	let searched = $state(false);
	let picked = $state<Food | null>(null);
	let grams = $state(100);
	let busy = $state(false);
	let error = $state('');

	const run = debounce(async (query: string) => {
		if (query.trim().length < 2) {
			results = [];
			searched = false;
			searching = false;
			return;
		}
		try {
			results = await api.get<Food[]>('/foods/search', { query: { q: query.trim() } });
		} catch {
			results = [];
		} finally {
			searching = false;
			searched = true;
		}
	}, 250);

	function oninput() {
		searching = q.trim().length >= 2;
		run(q);
	}

	function pick(f: Food) {
		picked = f;
		grams = Math.round(f.default_serving_g || 100);
		error = '';
	}

	const macros = $derived(picked ? scaleMacros(foodPer100(picked), grams) : null);
	const maxGrams = $derived(picked ? Math.max(500, Math.round((picked.default_serving_g || 100) * 4)) : 500);

	async function add() {
		if (!picked) return;
		busy = true;
		error = '';
		try {
			const log = await api.post<FoodLog>('/nutrition/logs', {
				meal,
				date,
				items: [{ food_id: picked.id, name: picked.name, grams }]
			});
			toast.success(t('nutrition.added', { name: picked.name }));
			onlogged?.(log);
			picked = null;
			open = false;
		} catch (e) {
			error = errorMessage(e, t('common.error'));
		} finally {
			busy = false;
		}
	}
</script>

{#snippet addFooter()}
	<Button block loading={busy} onclick={add}>{t('nutrition.add_to', { meal: t(`meal.${meal}`) })}</Button>
{/snippet}

<BottomSheet
	bind:open
	title={picked ? picked.name : t('nutrition.search_title')}
	fullHeight
	onclose={() => (picked = null)}
	footer={picked ? addFooter : undefined}
>
	{#if !picked}
		<div class="sticky top-0 z-10 bg-surface pt-1 pb-3">
			<div class="relative">
				<Search size={18} class="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-muted" />
				<input
					class="field pl-11"
					type="search"
					placeholder={t('nutrition.search_placeholder')}
					aria-label={t('nutrition.search_title')}
					bind:value={q}
					{oninput}
				/>
			</div>
		</div>
		{#if searching && !results.length}
			<div class="flex flex-col gap-2">
				{#each [0, 1, 2, 3] as i (i)}<Skeleton class="h-14 w-full" rounded="rounded-2xl" />{/each}
			</div>
		{:else if results.length}
			<ul class="flex flex-col divide-y divide-border">
				{#each results as f (f.id)}
					<li>
						<button type="button" class="flex min-h-14 w-full items-center gap-3 py-3 text-left active:opacity-70" onclick={() => pick(f)}>
							<span class="min-w-0 flex-1">
								<span class="block truncate text-[15px] font-medium">{f.name}</span>
								<span class="mt-0.5 block truncate text-[13px] text-muted">
									{f.local_name ? `${f.local_name} · ` : ''}{f.serving_label || `${fmt(f.default_serving_g)} g`}
								</span>
							</span>
							<span class="num shrink-0 text-right">
								<span class="block text-[15px] font-semibold">{fmt((f.kcal_per_100g * (f.default_serving_g || 100)) / 100)}</span>
								<span class="block text-xs text-muted">{t('unit.kcal')}</span>
							</span>
						</button>
					</li>
				{/each}
			</ul>
		{:else if searched}
			<EmptyState icon={Search} title={t('nutrition.search_empty')} body={t('nutrition.search_empty_body')} />
		{:else}
			<p class="px-1 pt-2 text-sm text-muted">{t('nutrition.search_hint')}</p>
		{/if}
	{:else if macros}
		<div class="flex flex-col gap-5 pt-1">
			<button type="button" class="-ml-1 inline-flex min-h-11 items-center gap-1 self-start text-sm font-medium text-muted" onclick={() => (picked = null)}>
				<ChevronLeft size={18} />{t('nutrition.back_to_results')}
			</button>
			<div class="flex items-end justify-between gap-4">
				<div>
					<p class="text-[13px] font-medium text-muted">{t('nutrition.serving')}</p>
					<p class="num mt-1 text-[40px] leading-none font-semibold tracking-tight">
						{fmt(grams)}<span class="ml-1 text-sm font-medium tracking-normal text-muted">g</span>
					</p>
				</div>
				<div class="text-right">
					<p class="num text-[28px] leading-none font-semibold tracking-tight">{fmt(macros.kcal)}</p>
					<p class="mt-1 text-xs text-muted">{t('unit.kcal')}</p>
				</div>
			</div>
			<Slider label={t('nutrition.serving')} min={5} max={maxGrams} step={5} bind:value={grams} />
			<div class="-mt-2 flex flex-wrap gap-2">
				{#if picked.default_serving_g}
					<button type="button" class="min-h-9 rounded-full bg-surface-2 px-3 text-[13px] font-medium" onclick={() => (grams = Math.round(picked!.default_serving_g))}>
						{picked.serving_label || t('nutrition.one_serving')} · {fmt(picked.default_serving_g)} g
					</button>
				{/if}
				{#each [50, 100, 200] as g (g)}
					<button type="button" class="num min-h-9 rounded-full bg-surface-2 px-3 text-[13px] font-medium" onclick={() => (grams = g)}>{g} g</button>
				{/each}
			</div>
			<MacroBar protein={macros.protein_g} fat={macros.fat_g} carbs={macros.carbs_g} />
			<div>
				<p class="mb-2 text-[13px] font-medium text-muted">{t('nutrition.meal')}</p>
				<ChoiceChips label={t('nutrition.meal')} size="sm" options={MEALS.map((m) => ({ value: m, label: t(`meal.${m}`) }))} bind:value={meal} />
			</div>
			{#if error}<p class="text-sm text-negative" role="alert">{error}</p>{/if}
		</div>
	{/if}
</BottomSheet>
