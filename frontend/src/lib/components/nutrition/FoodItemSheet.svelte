<script lang="ts">
	// Bottom sheet to edit one Food Lens item: rename (catalog suggestions), portion stepper + quick multiples of the
	// detected grams, live nutrition, AI details, remove. All changes are emitted to the page, which owns the recalc flow.
	import { Info, Pencil, Trash2 } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Stepper from '#lib/components/ui/Stepper.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { haptic } from '#lib/util/haptics.js';
	import type { Food, FoodLensItem } from '#lib/api/types.js';
	import FoodSuggest from './FoodSuggest.svelte';

	let {
		open = $bindable(false),
		item,
		baseGrams,
		syncing = false,
		onrename,
		ongrams,
		onremove,
		onclose
	}: {
		open?: boolean;
		item: FoodLensItem | null;
		/** Grams as originally detected; the quick chips are multiples of it. */
		baseGrams: number;
		syncing?: boolean;
		/** `food` is set when a catalog suggestion was picked, null for free text. */
		onrename: (name: string, food: Food | null) => void;
		ongrams: (g: number) => void;
		onremove: () => void;
		onclose?: () => void;
	} = $props();

	const MULTIPLES = [
		{ m: 0.5, label: '½×' },
		{ m: 1, label: '1×' },
		{ m: 1.5, label: '1.5×' },
		{ m: 2, label: '2×' }
	];
	const MAX_G = 3000;

	// Local editable copies that resync whenever the page (or the server) sends a new version of the item.
	let name = $derived(item?.name ?? '');
	let grams = $derived(Math.round(item?.grams ?? 0));
	let renaming = $state(false);
	let confirming = $state(false);
	let confirmTimer: ReturnType<typeof setTimeout> | null = null;

	const base = $derived(baseGrams > 0 ? baseGrams : (item?.grams ?? 100));
	const maxG = $derived(Math.min(MAX_G, Math.max(1000, Math.round((base * 4) / 50) * 50)));

	// A different item (or a fresh open) starts in display mode with no pending remove confirmation.
	$effect(() => {
		void item?.id;
		void open;
		renaming = false;
		confirming = false;
	});
	$effect(() => () => {
		if (confirmTimer) clearTimeout(confirmTimer);
	});

	function setGrams(g: number) {
		const v = Math.min(MAX_G, Math.max(5, Math.round(g)));
		grams = v;
		haptic(5);
		ongrams(v);
	}

	function pick(f: Food) {
		renaming = false;
		onrename(f.name, f);
	}

	function removeTap() {
		if (confirmTimer) clearTimeout(confirmTimer);
		if (!confirming) {
			confirming = true;
			haptic(8);
			confirmTimer = setTimeout(() => (confirming = false), 3000);
			return;
		}
		confirming = false;
		onremove();
	}

	function done() {
		open = false;
		onclose?.();
	}
</script>

{#snippet footer()}
	<div class="flex items-center gap-2">
		<Button variant={confirming ? 'danger' : 'secondary'} class={confirming ? '' : 'text-negative'} onclick={removeTap}>
			<Trash2 size={18} />{confirming ? t('lens.remove_confirm') : t('lens.remove')}
		</Button>
		<Button class="flex-1" onclick={done}>{t('common.done')}</Button>
	</div>
{/snippet}

<BottomSheet bind:open title={t('lens.edit_item')} {onclose} footer={item ? footer : undefined}>
	{#if item}
		<div class="flex flex-col gap-6 pt-1">
			<section>
				{#if renaming}
					<FoodSuggest
						bind:value={name}
						label={t('lens.item_name')}
						autofocus
						onpick={pick}
						oncommit={(n) => n !== item.name && onrename(n, null)}
						ondone={() => (renaming = false)}
					/>
				{:else}
					<button
						type="button"
						class="field flex h-12 items-center gap-2 text-left transition-colors active:bg-surface-3"
						aria-label={t('lens.rename', { name: item.name })}
						onclick={() => (renaming = true)}
					>
						<span class="min-w-0 flex-1 truncate text-[17px] font-semibold">{item.name}</span>
						<Pencil size={16} class="shrink-0 text-muted" aria-hidden="true" />
					</button>
				{/if}
				{#if item.estimated || (item.local_name && item.local_name !== item.name)}
					<div class="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1.5 px-1">
						{#if item.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
						{#if item.local_name && item.local_name !== item.name}<span class="text-[13px] text-muted">{item.local_name}</span>{/if}
					</div>
				{/if}
			</section>

			<section aria-label={t('lens.nutrition')}>
				<div class="flex items-center justify-between">
					<p class="text-[13px] font-medium text-muted">{t('lens.nutrition')}</p>
					<span class="flex items-center gap-1.5 text-xs text-muted" aria-live="polite">
						{#if syncing}<span class="size-3 animate-spin rounded-full border-2 border-muted border-t-transparent"></span>{t('lens.updating')}{/if}
					</span>
				</div>
				<div class="mt-1.5 flex items-end justify-between gap-3">
					<p class="num text-[44px] leading-none font-semibold tracking-tight">
						{fmt(item.nutrition.kcal)}<span class="ml-1 text-sm font-medium tracking-normal text-muted">{t('unit.kcal')}</span>
					</p>
					<div class="text-right">
						<p class="text-xs font-medium text-muted">{t('macro.fiber')}</p>
						<p class="num mt-0.5 text-[15px] font-semibold">
							{fmt(item.nutrition.fiber_g)}<span class="ml-0.5 text-xs font-medium text-muted">g</span>
						</p>
					</div>
				</div>
				<MacroBar class="mt-4" protein={item.nutrition.protein_g} fat={item.nutrition.fat_g} carbs={item.nutrition.carbs_g} />
				{#if item.estimated}
					<p
						class="mt-4 flex gap-2 rounded-2xl px-3 py-2.5 text-[13px] leading-snug"
						style:background="color-mix(in oklab, var(--lm-warning) 12%, transparent)"
					>
						<Info size={16} class="mt-px shrink-0 text-warning" aria-hidden="true" />{t('lens.estimated_note')}
					</p>
				{/if}
			</section>

			<section aria-label={t('lens.portion')}>
				<div class="flex items-baseline justify-between gap-3">
					<p class="text-[13px] font-medium text-muted">{t('lens.portion')}</p>
					{#if item.household}<p class="truncate text-[13px] text-muted">≈ {item.household}</p>{/if}
				</div>
				<div class="mt-2">
					<Stepper bind:value={grams} label={t('lens.portion')} unit="g" step={5} min={5} max={maxG} onchange={(g) => ongrams(g)} />
				</div>
				<div class="mt-3 grid grid-cols-4 gap-2" role="group" aria-label={t('lens.portion_quick')}>
					{#each MULTIPLES as q (q.m)}
						{@const g = Math.max(5, Math.round(base * q.m))}
						{@const on = grams === g}
						<button
							type="button"
							class="flex min-h-12 flex-col items-center justify-center rounded-2xl transition-colors {on
								? 'bg-inverse text-inverse-text'
								: 'bg-surface-2 active:bg-surface-3'}"
							aria-pressed={on}
							aria-label="{q.label} · {fmt(g)} g"
							onclick={() => setGrams(g)}
						>
							<span class="text-[15px] leading-tight font-semibold">{q.label}</span>
							<span class="num text-[11px] leading-tight {on ? 'opacity-70' : 'text-muted'}">{fmt(g)} g</span>
						</button>
					{/each}
				</div>
				<p class="num mt-2 px-1 text-xs text-muted">{t('lens.portion_detected', { g: fmt(base) })}</p>
			</section>

			{#if item.cooking || item.confidence > 0 || item.hidden_calories?.length}
				<section class="overflow-hidden rounded-2xl bg-surface-2">
					<dl class="divide-y divide-border text-[14px]">
						{#if item.cooking}
							<div class="flex min-h-11 items-center justify-between gap-3 px-4 py-2">
								<dt class="text-muted">{t('lens.cooking')}</dt>
								<dd class="text-right font-medium">{item.cooking}</dd>
							</div>
						{/if}
						{#if item.confidence > 0}
							<div class="flex min-h-11 items-center justify-between gap-3 px-4 py-2">
								<dt class="text-muted">{t('lens.confidence')}</dt>
								<dd class="num font-medium">{fmt(item.confidence * 100)}%</dd>
							</div>
						{/if}
						{#if item.hidden_calories?.length}
							<div class="px-4 py-3">
								<dt class="text-muted">{t('lens.hidden_calories')}</dt>
								<dd class="mt-2 flex flex-wrap gap-1.5">
									{#each item.hidden_calories as h (h)}<span class="rounded-full bg-surface-3 px-2.5 py-1 text-xs">{h}</span>{/each}
								</dd>
							</div>
						{/if}
					</dl>
				</section>
			{/if}
		</div>
	{/if}
</BottomSheet>
