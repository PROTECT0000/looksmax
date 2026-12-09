<script lang="ts">
	// Food Lens result posted by the coach (card kind "food_scan"), with "Add to nutrition" (logs the scan to a meal).
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import type { Annotation, FoodScan } from '#lib/api/types.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { untrack } from 'svelte';

	let { scan }: { scan: FoodScan } = $props();
	let selectedId = $state<string | null>(null);

	type Meal = 'breakfast' | 'lunch' | 'dinner' | 'snack';
	const meals: Meal[] = ['breakfast', 'lunch', 'dinner', 'snack'];
	const h = new Date().getHours();
	let meal = $state<Meal | null>(h < 10 ? 'breakfast' : h < 15 ? 'lunch' : h < 17 ? 'snack' : h < 22 ? 'dinner' : 'snack');
	let logged = $state(untrack(() => scan.status === 'logged'));
	let saving = $state(false);

	// The card in chat history is a snapshot: refresh it for the current status and a non-expired photo URL.
	let fresh = $state<FoodScan | null>(null);
	$effect(() => {
		const id = scan.id;
		if (!id) return;
		api
			.get<FoodScan>(`/foodlens/scans/${id}`)
			.then((s) => {
				fresh = s;
				if (s.status === 'logged') logged = true;
			})
			.catch(() => {});
	});
	const photoUrl = $derived(fresh?.photo?.url ?? scan.photo?.url);

	async function addToNutrition() {
		if (!meal) return;
		saving = true;
		try {
			await api.post(`/foodlens/scans/${scan.id}/log`, {
				meal,
				items: items.map((it) => ({ id: it.id, name: it.name, grams: it.grams, food_id: it.food_id ?? null, box: it.box }))
			});
			logged = true;
			toast.success(t('coach.card.added', { meal: t(`meal.${meal}`) }));
		} catch (e) {
			if (e instanceof ApiError && e.code === 'scan_logged') logged = true;
			else toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}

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
	{#if photoUrl}
		<VisionOverlay
			src={photoUrl}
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
				{#if logged}<Badge tone="positive">{t('coach.card.logged')}</Badge>{/if}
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
			{#if logged}
				<Button href="/nutrition" variant="secondary" size="sm" block class="mt-3">{t('coach.card.open_nutrition')}</Button>
			{:else if items.length}
				<div class="mt-3 flex flex-col gap-2.5">
					<ChoiceChips label={t('coach.card.meal')} size="sm" options={meals.map((m) => ({ value: m, label: t(`meal.${m}`) }))} bind:value={meal} />
					<Button size="sm" block loading={saving} disabled={!meal} onclick={addToNutrition}>{t('coach.card.add_to_nutrition')}</Button>
				</div>
			{/if}
		{/if}
	</div>
</div>
