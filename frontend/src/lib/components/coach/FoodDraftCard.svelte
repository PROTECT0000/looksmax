<script lang="ts">
	// Meal prepared by the coach (card kind "food_draft"). Nothing is saved here: "Review & save" opens the draft in
	// Nutrition, where the user adjusts portions, picks the meal and saves.
	import { goto } from '$app/navigation';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import type { FoodDraft } from '#lib/api/types.js';
	import { stashDraft } from '#lib/components/nutrition/draft.js';
	import { fmt, fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';

	let { draft }: { draft: FoodDraft } = $props();

	const items = $derived(draft.items ?? []);
	const totals = $derived(draft.totals);

	function review() {
		stashDraft(draft);
		goto('/nutrition?review=draft');
	}
</script>

<div class="w-full rounded-[20px] bg-surface-2 p-4">
	<div class="flex items-center justify-between gap-2">
		<span class="text-[13px] font-medium text-muted">
			{t(`meal.${draft.meal}`)}{#if draft.date && draft.date !== isoDate()} · {fmtDate(draft.date, { day: 'numeric', month: 'short' })}{/if}
		</span>
		<Badge tone="neutral">{t('coach.card.draft')}</Badge>
	</div>
	<div class="mt-1 flex items-baseline">
		<span class="num text-2xl font-semibold tracking-tight">{fmt(totals?.kcal ?? 0)}</span>
		<span class="ml-1 text-xs font-medium text-muted">{t('unit.kcal')}</span>
	</div>
	<p class="num mt-1 text-[13px] text-muted">
		{t('macro.p')} {fmt(totals?.protein_g ?? 0)} g · {t('macro.c')} {fmt(totals?.carbs_g ?? 0)} g · {t('macro.f')} {fmt(totals?.fat_g ?? 0)} g
	</p>
	<ul class="mt-3 flex flex-col gap-1">
		{#each items as it, i (i)}
			<li class="flex min-h-9 items-center gap-2 text-[14px]">
				<span class="min-w-0 flex-1 truncate">{it.name}</span>
				{#if it.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
				<span class="num text-muted">{fmt(it.grams)} g</span>
				<span class="num w-14 text-right font-medium">{fmt(it.nutrition?.kcal ?? 0)}</span>
			</li>
		{/each}
	</ul>
	<p class="mt-3 text-[13px] text-muted">{t('coach.card.not_saved')}</p>
	<Button size="sm" block class="mt-2" onclick={review}>{t('coach.card.review_save')}</Button>
</div>
