<script lang="ts">
	// Popover content for one Food Lens item: rename (catalog suggestions), portion slider, macros, remove.
	import { Trash2 } from '@lucide/svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Slider from '#lib/components/ui/Slider.svelte';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import type { Food, FoodLensItem } from '#lib/api/types.js';
	import FoodSuggest from './FoodSuggest.svelte';
	import MacroLine from './MacroLine.svelte';

	let {
		item,
		onrename,
		ongrams,
		onremove
	}: {
		item: FoodLensItem;
		onrename: (name: string, foodId: string | null) => void;
		ongrams: (g: number) => void;
		onremove: () => void;
	} = $props();

	// Local editable copies that resync when the server returns a new version of the item.
	let name = $derived(item.name);
	let grams = $derived(Math.round(item.grams));
	const max = $derived(Math.max(600, Math.round(item.grams * 3 / 50) * 50));

	function pick(f: Food) {
		onrename(f.name, f.id);
	}
</script>

<div class="flex flex-col gap-3">
	<div class="flex items-center gap-2">
		<div class="min-w-0 flex-1">
			<FoodSuggest bind:value={name} label={t('lens.item_name')} onpick={pick} oncommit={(n) => n !== item.name && onrename(n, null)} />
		</div>
		<button
			type="button"
			class="grid size-11 shrink-0 place-items-center rounded-full bg-surface-2 text-negative active:scale-95"
			aria-label={t('lens.remove_item', { name: item.name })}
			onclick={onremove}
		>
			<Trash2 size={18} />
		</button>
	</div>

	<div class="flex flex-wrap items-center gap-1.5">
		{#if item.estimated}<Badge tone="warning">{t('common.estimated')}</Badge>{/if}
		{#if item.local_name && item.local_name !== item.name}<span class="text-xs text-muted">{item.local_name}</span>{/if}
		{#if item.cooking}<span class="text-xs text-muted">· {item.cooking}</span>{/if}
	</div>

	<div class="flex items-end justify-between gap-3">
		<div>
			<p class="text-xs font-medium text-muted">{t('lens.portion')}</p>
			<p class="num text-[26px] leading-none font-semibold tracking-tight">
				{fmt(grams)}<span class="ml-0.5 text-xs font-medium tracking-normal text-muted">g</span>
			</p>
			{#if item.household}<p class="mt-1 text-xs text-muted">≈ {item.household}</p>{/if}
		</div>
		<div class="text-right">
			<p class="num text-[26px] leading-none font-semibold tracking-tight">{fmt(item.nutrition.kcal)}</p>
			<p class="mt-1 text-xs text-muted">{t('unit.kcal')}</p>
		</div>
	</div>
	<div class="-my-2">
		<Slider label={t('lens.portion')} min={5} max={max} step={5} bind:value={grams} color="var(--lm-data)" oninput={(g) => ongrams(g)} />
	</div>
	<MacroLine m={item.nutrition} fiber />

	{#if item.hidden_calories?.length}
		<div>
			<p class="mb-1.5 text-xs font-medium text-muted">{t('lens.hidden_calories')}</p>
			<div class="flex flex-wrap gap-1.5">
				{#each item.hidden_calories as h (h)}<span class="rounded-full bg-surface-2 px-2.5 py-1 text-xs">{h}</span>{/each}
			</div>
		</div>
	{/if}
</div>
