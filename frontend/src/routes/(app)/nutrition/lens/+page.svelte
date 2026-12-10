<script lang="ts">
	// Food Lens: photo → SSE scan (detect + match) → interactive overlay → per-item edit sheet → save to log.
	// Tapping a list row or a box opens FoodItemSheet; mouse hover over a box only shows a short summary.
	import { goto } from '$app/navigation';
	import { onDestroy } from 'svelte';
	import { ChevronRight, Move, RotateCcw, SquareDashedMousePointer, TriangleAlert, X } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import PhotoCapture from '#lib/components/ui/PhotoCapture.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { overlayColor } from '#lib/components/vision/colors.js';
	import LensStages from '#lib/components/nutrition/LensStages.svelte';
	import FoodItemSheet from '#lib/components/nutrition/FoodItemSheet.svelte';
	import MacroLine from '#lib/components/nutrition/MacroLine.svelte';
	import NutrientTiles from '#lib/components/nutrition/NutrientTiles.svelte';
	import { MEALS, foodPer100, mealForNow, scaleMacros, sumMacros } from '#lib/components/nutrition/util.js';
	import { ApiError, api, postSSE } from '#lib/api/client.js';
	import { errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { track } from '#lib/analytics/track.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { debounce, haptic } from '#lib/util/haptics.js';
	import { isoDate } from '#lib/util/date.js';
	import type { Annotation, Box, Food, FoodLensEdit, FoodLensItem, FoodLog, FoodScan, Meal, Photo } from '#lib/api/types.js';

	type Phase = 'loading' | 'capture' | 'scanning' | 'review' | 'error';
	// ?scan=<id> opens a scan made elsewhere (e.g. a Food Lens card in the coach) for review before saving.
	const openScanId = new URL(location.href).searchParams.get('scan');
	let phase = $state<Phase>(openScanId ? 'loading' : 'capture');
	let photo = $state<Photo | null>(null);
	let stage = $state('detecting');
	let stageMsg = $state('');
	let scanError = $state<unknown>(null);
	let scan = $state<FoodScan | null>(null);
	let items = $state<FoodLensItem[]>([]);
	let removed = $state<FoodLensEdit[]>([]);
	let selectedId = $state<string | null>(null);
	let hoverId = $state<string | null>(null);
	let sheetId = $state<string | null>(null);
	let sheetOpen = $state(false);
	// Grams as first detected per item: the sheet's quick-portion chips are multiples of it.
	let detected = $state<Record<string, number>>({});
	let drawMode = $state(false);
	let adjust = $state(false);
	let meal = $state<Meal>(mealForNow());
	// Share of the photographed food actually eaten (1, 0.5 or 0.25); scales grams when saving.
	let portion = $state(1);
	let syncing = $state(false);
	let saving = $state(false);
	let adding = $state(false);
	let ctrl: AbortController | null = null;
	let editVersion = 0;

	track('feature_opened', { feature: 'foodlens' });

	if (openScanId) {
		api
			.get<FoodScan>(`/foodlens/scans/${openScanId}`)
			.then(async (s) => {
				if (s.status === 'logged') {
					toast.show(t('lens.already_saved'));
					await goto('/nutrition', { replaceState: true });
					return;
				}
				applyScan(s);
				phase = 'review';
			})
			.catch((e) => {
				scanError = e;
				phase = 'error';
			});
	}
	onDestroy(() => {
		ctrl?.abort();
		recalc.cancel();
	});

	async function startScan(p: Photo) {
		photo = p;
		phase = 'scanning';
		stage = 'detecting';
		stageMsg = '';
		scanError = null;
		ctrl?.abort();
		ctrl = new AbortController();
		let finished = false;
		try {
			await postSSE(
				'/foodlens/scans',
				{ photo_id: p.id },
				(event, data) => {
					const d = data as Record<string, unknown>;
					if (event === 'progress') {
						stage = String(d.stage ?? stage);
						stageMsg = typeof d.message === 'string' ? d.message : '';
					} else if (event === 'done') {
						finished = true;
						applyScan(d.scan as FoodScan);
						phase = 'review';
						haptic(12);
					} else if (event === 'error') {
						finished = true;
						scanError = new ApiError(500, String(d.code ?? 'scan_failed'), String(d.message ?? ''));
						phase = 'error';
					}
				},
				ctrl.signal
			);
			if (!finished) {
				scanError = null;
				phase = 'error';
			}
		} catch (e) {
			if ((e as Error)?.name === 'AbortError') return;
			scanError = e;
			phase = 'error';
		}
	}

	function applyScan(s: FoodScan) {
		scan = s;
		const gone = new Set(removed.map((r) => r.id));
		items = s.items.filter((i) => !gone.has(i.id));
		for (const i of items) detected[i.id] ??= i.grams;
	}

	function retake() {
		ctrl?.abort();
		recalc.cancel();
		phase = 'capture';
		photo = null;
		scan = null;
		items = [];
		removed = [];
		detected = {};
		selectedId = null;
		sheetOpen = false;
		sheetId = null;
		drawMode = false;
		adjust = false;
	}

	const edits = (): FoodLensEdit[] => [
		...items.map((i) => ({ id: i.id, name: i.name, grams: Math.round(i.grams), food_id: i.food_id ?? null, box: i.box })),
		...removed
	];

	const recalc = debounce(async () => {
		if (!scan) return;
		const version = editVersion;
		syncing = true;
		try {
			const s = await api.post<FoodScan>(`/foodlens/scans/${scan.id}/recalc`, { items: edits() });
			if (version === editVersion) applyScan(s);
		} catch (e) {
			toast.error(errorMessage(e, t('lens.sync_failed')));
		} finally {
			if (version === editVersion) syncing = false;
		}
	}, 400);

	function changed() {
		editVersion++;
		syncing = true;
		recalc();
	}

	function update(id: string, patch: Partial<FoodLensItem>) {
		items = items.map((i) => {
			if (i.id !== id) return i;
			const next = { ...i, ...patch };
			if (patch.grams !== undefined || patch.per_100g !== undefined) next.nutrition = scaleMacros(next.per_100g, next.grams);
			return next;
		});
		changed();
	}

	// A picked catalog food updates nutrition instantly; free text waits for the server to re-match.
	function rename(id: string, name: string, food: Food | null) {
		if (food) update(id, { name, food_id: food.id, local_name: food.local_name, per_100g: foodPer100(food), estimated: false });
		else update(id, { name, food_id: null });
	}

	function openItem(id: string) {
		selectedId = id;
		sheetId = id;
		sheetOpen = true;
		haptic(6);
	}

	function sheetClosed() {
		selectedId = null;
		hoverId = null;
	}

	function remove(id: string) {
		const it = items.find((i) => i.id === id);
		if (!it) return;
		removed = [...removed, { id: it.id, name: it.name, grams: Math.round(it.grams), food_id: it.food_id ?? null, box: it.box, removed: true }];
		items = items.filter((i) => i.id !== id);
		selectedId = null;
		hoverId = null;
		sheetOpen = false;
		haptic(8);
		changed();
	}

	async function boxDrawn(box: Box) {
		if (!scan) return;
		adding = true;
		try {
			const item = await api.post<FoodLensItem>(`/foodlens/scans/${scan.id}/items`, { box });
			items = [...items, item];
			detected[item.id] ??= item.grams;
			selectedId = item.id;
			haptic(10);
			changed();
		} catch (e) {
			toast.error(errorMessage(e, t('lens.add_failed')));
		} finally {
			adding = false;
		}
	}

	async function save() {
		if (!scan) return;
		recalc.cancel();
		saving = true;
		try {
			const log = await api.post<FoodLog>(`/foodlens/scans/${scan.id}/log`, { meal, date: isoDate(), items: edits(), portion });
			toast.success(t('lens.saved', { meal: t(`meal.${meal}`), kcal: fmt(log.totals?.kcal ?? totals.kcal) }));
			await goto('/nutrition');
		} catch (e) {
			toast.error(errorMessage(e, t('lens.save_failed')));
		} finally {
			saving = false;
		}
	}

	const byId = $derived(new Map(items.map((i) => [i.id, i])));
	const sheetItem = $derived(sheetId ? (byId.get(sheetId) ?? null) : null);
	const annotations = $derived<Annotation[]>(
		items.map((i) => ({ id: i.id, kind: 'box', label: i.name, category: i.estimated ? 'estimated' : 'food', coords: i.box }))
	);
	const plateTotals = $derived(sumMacros(items.map((i) => i.nutrition)));
	// What is eaten: the plate scaled by the chosen portion (unknown values stay unknown).
	const totals = $derived(
		Object.fromEntries(
			Object.entries(plateTotals).map(([k, v]) => [k, typeof v === 'number' ? v * portion : v])
		) as typeof plateTotals
	);
	const afterMeal = $derived(scan ? scan.day.consumed_kcal + totals.kcal : 0);
	const leftAfter = $derived(scan ? scan.day.target_kcal - afterMeal : 0);
	const rejected = $derived(scan && (scan.status === 'rejected' || scan.status === 'failed'));
	const previewSrc = $derived(scan?.photo.url ?? photo?.url ?? '');
</script>

<Header title={t('capture.foodlens')} back="/nutrition" subtitle={phase === 'capture' ? t('lens.subtitle') : undefined} />

{#if phase === 'loading'}
	<Skeleton class="aspect-[4/5] w-full" rounded="rounded-[var(--radius-card)]" />
	<Skeleton class="mt-4 h-24 w-full" rounded="rounded-2xl" />
{:else if phase === 'capture'}
	<PhotoCapture kind="food" facing="environment" aspect="4 / 5" label={t('lens.capture_label')} hint={t('lens.capture_hint')} onuploaded={startScan} />
	<ul class="mt-5 flex flex-col gap-2 px-1 text-[13px] text-muted">
		<li>{t('lens.tip_1')}</li>
		<li>{t('lens.tip_2')}</li>
	</ul>
{:else if phase === 'scanning' && photo}
	<div class="relative overflow-hidden rounded-[var(--radius-card)] bg-surface-2" style:aspect-ratio="{photo.analysis_width} / {photo.analysis_height}">
		<img src={photo.url} alt={t('lens.photo_alt')} class="absolute inset-0 h-full w-full object-cover" />
		<div class="absolute inset-0 bg-black/30"></div>
		<div class="scanline absolute inset-x-0 h-24" aria-hidden="true"></div>
	</div>
	<Card class="mt-4 p-5">
		<LensStages {stage} message={stageMsg} />
	</Card>
{:else if phase === 'error'}
	<Card>
		<ErrorState error={scanError} message={scanError ? undefined : t('lens.scan_failed')} onretry={() => photo && startScan(photo)} />
		<div class="flex justify-center pb-4">
			<Button variant="ghost" size="sm" onclick={retake}><RotateCcw size={16} />{t('photo.retake')}</Button>
		</div>
	</Card>
{:else if phase === 'review' && scan}
	{#if rejected}
		<div class="relative overflow-hidden rounded-[var(--radius-card)]" style:aspect-ratio="{scan.photo.analysis_width} / {scan.photo.analysis_height}">
			<img src={previewSrc} alt={t('lens.photo_alt')} class="absolute inset-0 h-full w-full object-cover opacity-60" />
		</div>
		<Card class="mt-4">
			<div class="flex gap-3">
				<TriangleAlert size={20} class="mt-0.5 shrink-0 text-warning" />
				<div>
					<p class="text-[15px] font-semibold">{t('lens.rejected_title')}</p>
					<p class="mt-1 text-sm leading-relaxed text-muted">{scan.message || t('lens.rejected_body')}</p>
				</div>
			</div>
			<Button block class="mt-4" onclick={retake}><RotateCcw size={18} />{t('photo.retake')}</Button>
		</Card>
	{:else}
		<div class="mb-3 flex items-center gap-2">
			<Button
				size="sm"
				variant={drawMode ? 'primary' : 'secondary'}
				onclick={() => {
					drawMode = !drawMode;
					selectedId = null;
				}}
				loading={adding}
			>
				{#if drawMode}<X size={16} />{t('common.cancel')}{:else}<SquareDashedMousePointer size={16} />{t('lens.add_missed')}{/if}
			</Button>
			<Button size="sm" variant={adjust ? 'primary' : 'secondary'} aria-pressed={adjust} onclick={() => (adjust = !adjust)}>
				<Move size={16} />{t('lens.adjust_boxes')}
			</Button>
			<span class="ml-auto flex items-center gap-1.5 text-xs text-muted" aria-live="polite">
				{#if syncing}<span class="size-3 animate-spin rounded-full border-2 border-muted border-t-transparent"></span>{t('lens.updating')}{/if}
			</span>
		</div>

		{#snippet summary(a: Annotation)}
			{@const item = byId.get(a.id)}
			{#if item}
				<div class="flex items-center gap-2">
					<span class="size-2 shrink-0 rounded-full" style:background={overlayColor(a.category)} aria-hidden="true"></span>
					<p class="min-w-0 flex-1 truncate text-[14px] font-semibold">{item.name}</p>
					<p class="num shrink-0 text-[14px] font-semibold">
						{fmt(item.nutrition.kcal)}<span class="ml-0.5 text-xs font-medium text-muted">{t('unit.kcal')}</span>
					</p>
				</div>
				<MacroLine m={item.nutrition} class="mt-1 flex-nowrap" />
			{/if}
		{/snippet}

		<VisionOverlay
			src={previewSrc}
			width={scan.photo.analysis_width}
			height={scan.photo.analysis_height}
			{annotations}
			alt={t('lens.photo_alt')}
			bind:selectedId
			bind:hoverId
			bind:drawMode
			editable={adjust}
			onBoxDrawn={boxDrawn}
			onChange={(id, coords) => update(id, { box: coords as Box })}
			popover={summary}
			popoverOn="hover"
			popoverWidth={240}
			onSelect={(id) => !adjust && openItem(id)}
			labelFor={(a) => `${a.label} · ${fmt(byId.get(a.id)?.nutrition.kcal ?? 0)}`}
		/>

		<section class="mt-4" aria-label={t('lens.items')}>
			{#if items.length === 0}
				<Card><p class="py-4 text-center text-sm text-muted">{t('lens.no_items')}</p></Card>
			{:else}
				<ul class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
					{#each items as item (item.id)}
						{@const on = selectedId === item.id || hoverId === item.id}
						<li>
							<button
								type="button"
								class="flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left transition-colors {on ? 'bg-surface-2' : 'active:bg-surface-2'}"
								aria-haspopup="dialog"
								onclick={() => openItem(item.id)}
								onpointerenter={(e) => e.pointerType === 'mouse' && (hoverId = item.id)}
								onpointerleave={(e) => e.pointerType === 'mouse' && (hoverId = null)}
							>
								<span class="size-2.5 shrink-0 rounded-full" style:background={overlayColor(item.estimated ? 'estimated' : 'food')} aria-hidden="true"></span>
								<span class="min-w-0 flex-1">
									<span class="flex items-center gap-1.5">
										<span class="truncate text-[15px] font-medium">{item.name}</span>
										{#if item.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
									</span>
									<span class="num mt-0.5 block text-xs text-muted">{fmt(item.grams)} g{item.household ? ` · ${item.household}` : ''}</span>
								</span>
								<span class="num shrink-0 text-right">
									<span class="block text-[15px] font-semibold">{fmt(item.nutrition.kcal)}</span>
									<span class="block text-xs text-muted">{t('unit.kcal')}</span>
								</span>
								<ChevronRight size={18} class="-mr-1 shrink-0 text-subtle" aria-hidden="true" />
							</button>
						</li>
					{/each}
				</ul>
			{/if}
		</section>

		<Card class="mt-4">
			<p class="mb-3 text-[13px] font-medium text-muted">{t('lens.this_meal')}</p>
			<MacroBar protein={totals.protein_g} fat={totals.fat_g} carbs={totals.carbs_g} />
			<NutrientTiles class="mt-3" m={totals} />
			<p class="mt-4 mb-2 text-[13px] font-medium text-muted">{t('lens.portion')}</p>
			<ChoiceChips
				label={t('lens.portion')}
				size="sm"
				options={[
					{ value: 1, label: t('lens.portion_1') },
					{ value: 0.5, label: t('lens.portion_half') },
					{ value: 0.25, label: t('lens.portion_quarter') }
				]}
				bind:value={portion}
			/>
			<p class="mt-4 mb-2 text-[13px] font-medium text-muted">{t('lens.log_as')}</p>
			<ChoiceChips label={t('lens.log_as')} size="sm" options={MEALS.map((m) => ({ value: m, label: t(`meal.${m}`) }))} bind:value={meal} />
		</Card>

		<div class="sticky bottom-[calc(max(env(safe-area-inset-bottom),8px)+84px)] z-20 mt-4">
			<div class="flex items-center gap-3 rounded-[var(--radius-card)] bg-surface-2 p-3 shadow-[0_8px_30px_rgba(0,0,0,0.35)] ring-1 ring-border">
				<Ring value={afterMeal} max={scan.day.target_kcal} label={t('lens.day_ring')} size={52} stroke={6}>
					{#snippet center()}
						<span class="num text-[11px] font-semibold">{scan && scan.day.target_kcal > 0 ? fmt((afterMeal / scan.day.target_kcal) * 100) : 0}%</span>
					{/snippet}
				</Ring>
				<div class="min-w-0 flex-1">
					<p class="num text-[22px] leading-none font-semibold tracking-tight">
						{fmt(totals.kcal)}<span class="ml-1 text-xs font-medium tracking-normal text-muted">{t('unit.kcal')}</span>
					</p>
					<p class="num mt-1 truncate text-xs text-muted">
						{leftAfter >= 0 ? t('lens.left_after', { kcal: fmt(leftAfter) }) : t('lens.over_after', { kcal: fmt(-leftAfter) })}
					</p>
				</div>
				<Button onclick={save} loading={saving} disabled={items.length === 0}>{t('lens.save')}</Button>
			</div>
		</div>
	{/if}
{/if}

<FoodItemSheet
	bind:open={sheetOpen}
	item={sheetItem}
	baseGrams={sheetId ? (detected[sheetId] ?? sheetItem?.grams ?? 0) : 0}
	{syncing}
	onrename={(name, food) => sheetItem && rename(sheetItem.id, name, food)}
	ongrams={(g) => sheetItem && update(sheetItem.id, { grams: g })}
	onremove={() => sheetItem && remove(sheetItem.id)}
	onclose={sheetClosed}
/>

<style>
	.scanline {
		background: linear-gradient(to bottom, transparent, color-mix(in oklab, var(--lm-data) 45%, transparent), transparent);
		animation: scan 1.8s ease-in-out infinite alternate;
	}
	@keyframes scan {
		from {
			top: -6rem;
		}
		to {
			top: 100%;
		}
	}
</style>
