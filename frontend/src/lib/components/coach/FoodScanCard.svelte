<script lang="ts">
	// Read-only Food Lens result posted by the coach (card kind "food_scan").
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import type { Annotation, FoodScan } from '#lib/api/types.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';

	let { scan }: { scan: FoodScan } = $props();
	let selectedId = $state<string | null>(null);

	const items = $derived(scan.items ?? []);
	const annotations = $derived<Annotation[]>(
		items.map((it) => ({
			id: it.id,
			kind: 'box',
			label: it.name,
			category: it.estimated ? 'estimated' : 'food',
			coords: it.box,
			payload: { title: it.name, detail: `${fmt(it.grams)} g · ${fmt(it.nutrition?.kcal ?? 0)} kcal` }
		}))
	);
	const totals = $derived(scan.totals);
</script>

<div class="w-full overflow-hidden rounded-[20px] bg-surface-2">
	{#if scan.photo?.url}
		<VisionOverlay
			src={scan.photo.url}
			width={scan.photo.analysis_width}
			height={scan.photo.analysis_height}
			{annotations}
			alt={t('coach.card.food_scan_alt')}
			bind:selectedId
			rounded="rounded-none"
			labelFor={(a) => {
				const it = items.find((i) => i.id === a.id);
				return it ? `${it.name} · ${fmt(it.nutrition?.kcal ?? 0)}` : a.label;
			}}
		/>
	{/if}
	<div class="p-4">
		{#if scan.status === 'rejected'}
			<p class="text-sm text-muted">{scan.message || t('coach.card.food_rejected')}</p>
		{:else}
			<div class="flex items-baseline justify-between">
				<span class="num text-2xl font-semibold tracking-tight">{fmt(totals?.kcal ?? 0)}<span class="ml-1 text-xs font-medium text-muted">{t('unit.kcal')}</span></span>
				{#if scan.status === 'logged'}<Badge tone="positive">{t('coach.card.logged')}</Badge>{/if}
			</div>
			<p class="num mt-1 text-[13px] text-muted">
				{t('macro.p')} {fmt(totals?.protein_g ?? 0)} g · {t('macro.c')} {fmt(totals?.carbs_g ?? 0)} g · {t('macro.f')} {fmt(totals?.fat_g ?? 0)} g
			</p>
			<ul class="mt-3 flex flex-col">
				{#each items as it (it.id)}
					<li>
						<button
							type="button"
							class="flex min-h-10 w-full items-center gap-2 rounded-xl px-1 text-left text-[14px] {selectedId === it.id ? 'bg-surface-3' : ''}"
							onclick={() => (selectedId = selectedId === it.id ? null : it.id)}
						>
							<span class="min-w-0 flex-1 truncate">{it.name}</span>
							{#if it.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
							<span class="num text-muted">{fmt(it.grams)} g</span>
							<span class="num w-14 text-right font-medium">{fmt(it.nutrition?.kcal ?? 0)}</span>
						</button>
					</li>
				{/each}
			</ul>
			<Button href="/nutrition" variant="secondary" size="sm" block class="mt-3">{t('coach.card.open_nutrition')}</Button>
		{/if}
	</div>
</div>
