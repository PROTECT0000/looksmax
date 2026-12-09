<script lang="ts">
	// Landing mock of Food Lens using the real VisionOverlay on an AI-generated meal photo. Placeholder data only.
	import { onMount } from 'svelte';
	import { ScanLine } from '@lucide/svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import Slider from '#lib/components/ui/Slider.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { prefersReducedMotion } from '#lib/util/haptics.js';
	import type { Annotation } from '#lib/api/types.js';
	import { itemKcal as kcal, itemMacro as macro, mealItems, mealPhoto, mealTotals } from './meal.js';

	let items = $state(mealItems.map((i) => ({ ...i })));
	let shown = $state(0);
	let stage = $state<'detecting' | 'matching' | 'ready'>('detecting');
	let selectedId = $state<string | null>(null);

	const annotations = $derived<Annotation[]>(
		items.slice(0, shown).map((i) => ({
			id: i.id,
			kind: 'box',
			label: t(i.name),
			category: i.estimated ? 'estimated' : 'food',
			coords: i.box
		}))
	);
	const totals = $derived(mealTotals(items));
	const target = 2350;
	const consumedBefore = 720;

	onMount(() => {
		if (prefersReducedMotion()) {
			shown = items.length;
			stage = 'ready';
			return;
		}
		const timers: ReturnType<typeof setTimeout>[] = [];
		timers.push(setTimeout(() => (stage = 'matching'), 900));
		items.forEach((_, i) => timers.push(setTimeout(() => (shown = i + 1), 1500 + i * 240)));
		timers.push(setTimeout(() => (stage = 'ready'), 1500 + items.length * 240));
		// Open one popover to show the detail view, but only where it doesn't cover the summary.
		if (matchMedia('(min-width: 1024px)').matches)
			timers.push(setTimeout(() => selectedId === null && (selectedId = 'nasi'), 2400 + items.length * 240));
		return () => timers.forEach(clearTimeout);
	});
</script>

<div class="relative">
	<VisionOverlay
		src={mealPhoto.src}
		width={mealPhoto.width}
		height={mealPhoto.height}
		alt={t('landing.lens_photo_alt')}
		{annotations}
		bind:selectedId
		labelFor={(a) => {
			const it = items.find((i) => i.id === a.id);
			return it ? `${t(it.name)} · ${fmt(kcal(it))}` : a.label;
		}}
		rounded="rounded-[24px]"
	>
		{#snippet popover(a)}
			{@const it = items.find((i) => i.id === a.id)}
			{#if it}
				<div class="flex items-start justify-between gap-2">
					<div>
						<p class="text-[15px] font-semibold">{t(it.name)}</p>
						<p class="num mt-0.5 text-xs text-muted">{fmt(it.grams)} g</p>
					</div>
					{#if it.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
				</div>
				<p class="num mt-2 text-[28px] leading-none font-semibold tracking-tight">
					{fmt(kcal(it))}<span class="ml-1 text-xs font-medium text-muted">{t('unit.kcal')}</span>
				</p>
				<div class="num mt-2 flex gap-3 text-xs text-muted">
					<span><span class="font-semibold text-text">{fmt(macro(it, 1))}</span> g {t('macro.protein')}</span>
					<span><span class="font-semibold text-text">{fmt(macro(it, 2))}</span> g {t('macro.carbs')}</span>
					<span><span class="font-semibold text-text">{fmt(macro(it, 3))}</span> g {t('macro.fat')}</span>
				</div>
				<Slider label="{t(it.name)} g" min={10} max={400} step={5} bind:value={it.grams} />
				{#if it.id === 'nasi'}<p class="text-xs text-muted">{t('landing.lens_hidden')}</p>{/if}
			{/if}
		{/snippet}
	</VisionOverlay>

	<div class="pointer-events-none absolute top-3 left-3 flex items-center gap-1.5 rounded-full bg-black/70 px-3 py-1.5 text-xs font-medium text-white backdrop-blur" aria-live="polite">
		{#if stage === 'ready'}
			<ScanLine size={14} />{t('landing.lens_ready', { n: items.length })}
		{:else}
			<span class="size-3 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
			{t(stage === 'detecting' ? 'landing.lens_detecting' : 'landing.lens_matching')}
		{/if}
	</div>
</div>

<div class="mt-3 flex items-center gap-4 rounded-[24px] bg-surface p-4">
	<div class="min-w-0 flex-1">
		<p class="text-[13px] font-medium text-muted">{t('landing.lens_total')}</p>
		<p class="num mt-1 text-[32px] leading-none font-semibold tracking-tight">
			{fmt(totals.kcal)}<span class="ml-1 text-[13px] font-medium tracking-normal text-muted">{t('unit.kcal')}</span>
		</p>
		<MacroBar class="mt-3" protein={totals.p} carbs={totals.c} fat={totals.f} />
	</div>
	<div class="flex flex-col items-center">
		<Ring value={consumedBefore + totals.kcal} max={target} size={92} stroke={8} label={t('landing.lens_left')}>
			{#snippet center()}
				<div class="flex flex-col items-center leading-none">
					<span class="num text-lg font-semibold">{fmt(Math.max(0, target - consumedBefore - totals.kcal))}</span>
					<span class="mt-0.5 text-[10px] text-muted">{t('unit.kcal')}</span>
				</div>
			{/snippet}
		</Ring>
		<span class="mt-1.5 max-w-24 text-center text-[11px] leading-tight text-muted">{t('landing.lens_left')}</span>
	</div>
</div>
