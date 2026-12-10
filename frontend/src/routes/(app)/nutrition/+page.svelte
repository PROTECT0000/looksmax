<script lang="ts">
	import { CalendarDays, Info, Plus, ScanLine, Search, Trash2, Type, Utensils } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import StatTile from '#lib/components/ui/StatTile.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import TrendChart from '#lib/components/charts/TrendChart.svelte';
	import { movingAverage, rollingBand, type TrendPoint } from '#lib/components/charts/util.js';
	import DateStrip from '#lib/components/nutrition/DateStrip.svelte';
	import MacroLine from '#lib/components/nutrition/MacroLine.svelte';
	import NutrientRows from '#lib/components/nutrition/NutrientRows.svelte';
	import TextLogSheet from '#lib/components/nutrition/TextLogSheet.svelte';
	import FoodSearchSheet from '#lib/components/nutrition/FoodSearchSheet.svelte';
	import DraftLogSheet from '#lib/components/nutrition/DraftLogSheet.svelte';
	import { takeDraft } from '#lib/components/nutrition/draft.js';
	import { goto } from '$app/navigation';
	import { MEALS, mealForNow, sumMacros } from '#lib/components/nutrition/util.js';
	import { api } from '#lib/api/client.js';
	import { resource, errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, fmtDate, fmtTime, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';
	import type { FoodDraft, FoodLog, Meal, NutritionDay, NutritionHistory } from '#lib/api/types.js';

	// ?review=draft: a meal prepared by the coach waits in sessionStorage; open it for review on its date.
	const reviewing = new URL(location.href).searchParams.get('review') === 'draft';
	const initialDraft = reviewing ? takeDraft() : null;
	let date = $state(initialDraft?.date || isoDate());
	let draft = $state<FoodDraft | null>(initialDraft);
	let draftOpen = $state(initialDraft !== null);
	if (reviewing) goto('/nutrition', { replaceState: true });
	let range = $state<'7' | '30' | '90'>('30');

	const day = resource(() => api.get<NutritionDay>('/nutrition/day', { query: { date } }));
	const history = resource(() => api.get<NutritionHistory>('/nutrition/history', { query: { days: Number(range) } }));

	$effect(() => {
		void date;
		day.load();
	});
	$effect(() => {
		void range;
		history.load();
	});

	let textOpen = $state(false);
	let searchOpen = $state(false);
	let meal = $state<Meal>(mealForNow());
	let toDelete = $state<FoodLog | null>(null);
	let deleteOpen = $state(false);
	let deleting = $state(false);

	const d = $derived(day.data);
	const byMeal = $derived(
		MEALS.map((m) => {
			const logs = (d?.logs ?? []).filter((l) => l.meal === m);
			return { meal: m, logs, totals: sumMacros(logs.map((l) => l.totals)) };
		})
	);
	const remaining = $derived(d ? d.targets.calories - d.totals.kcal : 0);

	const caloriePoints = $derived.by<TrendPoint[]>(() => {
		const days = history.data?.days ?? [];
		const vals = days.map((x) => (x.kcal > 0 ? x.kcal : null));
		const ma = movingAverage(vals, 7);
		return days.map((x, i) => ({ date: x.date, value: vals[i], trend: vals[i] === null ? null : ma[i] }));
	});
	const weightPoints = $derived(
		rollingBand(
			(history.data?.weight ?? []).map((w) => ({ date: w.date, value: w.weight_kg, trend: w.trend_kg })),
			7
		)
	);

	function openAdd(m: Meal) {
		meal = m;
		searchOpen = true;
	}

	function onlogged() {
		day.load();
		history.load();
	}

	async function confirmDelete() {
		if (!toDelete) return;
		deleting = true;
		try {
			await api.del(`/nutrition/logs/${toDelete.id}`);
			toast.success(t('common.deleted'));
			deleteOpen = false;
			toDelete = null;
			day.load();
			history.load();
		} catch (e) {
			toast.error(errorMessage(e, t('common.error')));
		} finally {
			deleting = false;
		}
	}
</script>

<Header profile title={t('nav.nutrition')}>
	{#snippet actions()}
		<IconButton label={t('nutrition.meal_plan')} href="/nutrition/plan"><CalendarDays size={20} /></IconButton>
	{/snippet}
</Header>

<DateStrip bind:value={date} label={t('nutrition.pick_day')} />

<div class="mt-4 flex flex-col gap-4">
	{#if day.initial}
		<Skeleton class="h-64 w-full" rounded="rounded-[22px]" />
		<Skeleton class="h-14 w-full" rounded="rounded-[22px]" />
	{:else if day.error && !d}
		<Card><ErrorState error={day.error} onretry={() => day.load()} /></Card>
	{:else if d}
		<Card class="transition-opacity {day.loading ? 'opacity-60' : ''}">
			<div class="flex items-center gap-5">
				<Ring value={d.totals.kcal} max={d.targets.calories} label={t('macro.calories')} size={136} stroke={11}>
					{#snippet center()}
						<div class="flex flex-col items-center leading-none">
							<span class="num text-[30px] font-semibold tracking-tight">{fmt(Math.abs(remaining))}</span>
							<span class="mt-1 text-xs font-medium text-muted">{t('unit.kcal')} {t(remaining >= 0 ? 'chart.left' : 'chart.over')}</span>
						</div>
					{/snippet}
				</Ring>
				<div class="flex min-w-0 flex-1 flex-col gap-3">
					<StatTile size="sm" label={t('nutrition.eaten')} value={d.totals.kcal} unit={t('unit.kcal')} />
					<StatTile size="sm" label={t('nutrition.target')} value={d.targets.calories} unit={t('unit.kcal')} />
				</div>
			</div>
			<MacroBar
				class="mt-5"
				variant="targets"
				protein={d.totals.protein_g}
				fat={d.totals.fat_g}
				carbs={d.totals.carbs_g}
				targets={{ protein: d.targets.protein_g, fat: d.targets.fat_g, carbs: d.targets.carbs_g }}
			/>
			<NutrientRows class="mt-3" totals={d.totals} targets={d.targets} keys={['fiber']} />
		</Card>
		<Card class="transition-opacity {day.loading ? 'opacity-60' : ''}">
			<div class="mb-3 flex items-center gap-1.5">
				<h2 class="text-[15px] font-semibold">{t('nutrition.limits_title')}</h2>
				<button
					type="button"
					class="-m-2 grid place-items-center p-2 text-muted active:text-text"
					aria-label={t('nutrition.limit_tip')}
					onclick={() => toast.show(t('nutrition.limit_tip'))}
				>
					<Info size={14} aria-hidden="true" />
				</button>
			</div>
			<NutrientRows totals={d.totals} targets={d.targets} keys={['sugar', 'sodium']} />
		</Card>
	{/if}

	<div class="grid grid-cols-3 gap-2">
		<a href="/nutrition/lens" class="flex min-h-[76px] flex-col items-start justify-between rounded-[20px] bg-surface p-3 active:bg-surface-2">
			<ScanLine size={20} style="color: var(--lm-data)" />
			<span class="text-[13px] font-semibold">{t('capture.foodlens')}</span>
		</a>
		<button type="button" class="flex min-h-[76px] flex-col items-start justify-between rounded-[20px] bg-surface p-3 text-left active:bg-surface-2" onclick={() => (textOpen = true)}>
			<Type size={20} class="text-muted" />
			<span class="text-[13px] font-semibold">{t('nutrition.describe')}</span>
		</button>
		<button type="button" class="flex min-h-[76px] flex-col items-start justify-between rounded-[20px] bg-surface p-3 text-left active:bg-surface-2" onclick={() => openAdd(mealForNow())}>
			<Search size={20} class="text-muted" />
			<span class="text-[13px] font-semibold">{t('nutrition.search_short')}</span>
		</button>
	</div>

	{#if d}
		<section class="flex flex-col gap-3" aria-label={t('nutrition.meals')}>
			{#each byMeal as group (group.meal)}
				<Card padded={false}>
					<div class="flex items-center justify-between px-4 pt-3.5 pb-2">
						<h2 class="text-[15px] font-semibold">{t(`meal.${group.meal}`)}</h2>
						<div class="flex items-center gap-1">
							{#if group.logs.length}
								<span class="num text-[13px] text-muted"><span class="font-semibold text-text">{fmt(group.totals.kcal)}</span> {t('unit.kcal')}</span>
							{/if}
							<IconButton size={36} variant="ghost" label={t('nutrition.add_to', { meal: t(`meal.${group.meal}`) })} onclick={() => openAdd(group.meal)}>
								<Plus size={18} />
							</IconButton>
						</div>
					</div>
					{#if group.logs.length === 0}
						<p class="px-4 pb-4 text-[13px] text-subtle">{t('nutrition.meal_empty')}</p>
					{:else}
						{#each group.logs as log (log.id)}
							<div class="border-t border-border px-4 py-3">
								<div class="mb-1.5 flex items-center justify-between gap-2">
									<span class="flex items-center gap-2 text-xs text-muted">
										{fmtTime(log.logged_at)}
										<span aria-hidden="true">·</span>
										{tOr(`nutrition.source_${log.source}`, log.source)}
									</span>
									<button
										type="button"
										class="-mr-2 grid size-9 place-items-center rounded-full text-subtle active:bg-surface-2 active:text-negative"
										aria-label={t('nutrition.delete_log')}
										onclick={() => {
											toDelete = log;
											deleteOpen = true;
										}}
									>
										<Trash2 size={16} />
									</button>
								</div>
								<ul class="flex flex-col gap-2">
									{#each log.items as item (item.id)}
										<li class="flex items-start justify-between gap-3">
											<div class="min-w-0">
												<p class="flex flex-wrap items-center gap-1.5 text-[15px] font-medium">
													<span class="truncate">{item.name}</span>
													{#if item.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
												</p>
												<p class="num text-xs text-muted">{fmt(item.grams)} g</p>
											</div>
											<span class="num shrink-0 text-[15px] font-semibold">{fmt(item.kcal)}</span>
										</li>
									{/each}
								</ul>
								{#if log.note}<p class="mt-2 text-xs text-muted">{log.note}</p>{/if}
								<MacroLine class="mt-2" m={log.totals} limits />
							</div>
						{/each}
					{/if}
				</Card>
			{/each}
		</section>
	{/if}

	<section class="mt-4 flex flex-col gap-3" aria-labelledby="hist-h">
		<div class="flex items-center justify-between gap-3">
			<h2 id="hist-h" class="text-xl font-semibold tracking-tight">{t('nutrition.history')}</h2>
			<SegmentedControl
				size="sm"
				class="w-40"
				label={t('nutrition.history')}
				options={[
					{ value: '7', label: t('range.1w') },
					{ value: '30', label: t('range.1m') },
					{ value: '90', label: t('range.3m') }
				]}
				bind:value={range}
			/>
		</div>
		{#if history.initial}
			<Skeleton class="h-56 w-full" rounded="rounded-[22px]" />
		{:else if history.error && !history.data}
			<Card><ErrorState error={history.error} onretry={() => history.load()} /></Card>
		{:else if history.data}
			<Card class="transition-opacity {history.loading ? 'opacity-60' : ''}">
				<StatTile label={t('nutrition.daily_average')} value={history.data.average_kcal} unit={t('unit.kcal')} />
				<TrendChart
					class="mt-4"
					points={caloriePoints}
					label={t('nutrition.calories_chart')}
					color="var(--lm-energy)"
					unit={t('unit.kcal')}
					digits={0}
					target={d?.targets.calories ?? null}
					valueLabel={t('nutrition.logged')}
					trendLabel={t('nutrition.avg7')}
				/>
				<p class="mt-2 flex items-center gap-3 text-xs text-muted">
					<span class="flex items-center gap-1.5"><span class="h-0.5 w-3 rounded-full bg-energy"></span>{t('nutrition.avg7')}</span>
					<span class="flex items-center gap-1.5"><span class="h-0 w-3 border-t-[1.5px] border-dashed border-muted"></span>{t('chart.target')}</span>
				</p>
			</Card>
			<Card class="transition-opacity {history.loading ? 'opacity-60' : ''}">
				{@const w = history.data.weight.filter((p) => p.trend_kg !== null || p.weight_kg !== null)}
				{@const last = w[w.length - 1]}
				<StatTile
					label={t('nutrition.weight_trend')}
					value={last ? (last.trend_kg ?? last.weight_kg) : null}
					unit={t('unit.kg')}
					digits={1}
					delta={w.length > 1 && last ? (last.trend_kg ?? last.weight_kg ?? 0) - (w[0].trend_kg ?? w[0].weight_kg ?? 0) : null}
					deltaUnit=" kg"
					goodDirection="none"
					deltaLabel={w.length > 1 ? t('nutrition.since', { date: fmtDate(w[0].date) }) : ''}
				/>
				<TrendChart
					class="mt-4"
					points={weightPoints}
					label={t('nutrition.weight_trend')}
					color="var(--lm-trend)"
					unit={t('unit.kg')}
					digits={1}
					valueLabel={t('nutrition.scale_weight')}
					trendLabel={t('nutrition.trend_weight')}
				/>
			</Card>
		{/if}
	</section>

	<a href="/nutrition/plan" class="flex min-h-16 items-center gap-3 rounded-[22px] bg-surface px-4 active:bg-surface-2">
		<span class="grid w-6 shrink-0 place-items-center text-muted"><Utensils size={21} /></span>
		<span class="flex-1">
			<span class="block text-[15px] font-semibold">{t('nutrition.meal_plan')}</span>
			<span class="block text-[13px] text-muted">{t('nutrition.meal_plan_sub')}</span>
		</span>
	</a>
</div>

<TextLogSheet bind:open={textOpen} {date} bind:meal {onlogged} />
<FoodSearchSheet bind:open={searchOpen} {date} bind:meal {onlogged} />
<DraftLogSheet bind:open={draftOpen} {draft} {onlogged} />

<BottomSheet bind:open={deleteOpen} title={t('nutrition.delete_title')} description={t('nutrition.delete_body')}>
	<div class="flex flex-col gap-2 pt-2">
		<Button variant="danger" block loading={deleting} onclick={confirmDelete}>{t('common.delete')}</Button>
		<Button variant="secondary" block onclick={() => (deleteOpen = false)}>{t('common.cancel')}</Button>
	</div>
</BottomSheet>
