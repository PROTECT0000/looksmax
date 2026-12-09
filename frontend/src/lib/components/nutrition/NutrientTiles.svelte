<script lang="ts">
	// Small Fiber / Sugar / Sodium tiles for one Food Lens item or meal. Plain values; a sugar or sodium tile uses the
	// warning color only when the amount is high for one item (ITEM_HIGH). Unknown values (older data) show "–".
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import type { Macros } from '#lib/api/types.js';
	import { NUTRIENT_UNIT, isHigh, nutrientValue, type LimitKind } from './util.js';

	let { m, class: cls = '' }: { m: Macros; class?: string } = $props();

	const tiles = $derived([
		{ key: 'fiber', label: t('macro.fiber'), v: m.fiber_g ?? 0, unit: 'g', high: false },
		...(['sugar', 'sodium'] as LimitKind[]).map((kind) => {
			const v = nutrientValue(m, kind);
			return { key: kind, label: t(`nutrition.${kind}`), v, unit: NUTRIENT_UNIT[kind], high: isHigh(v, kind) };
		})
	]);
</script>

<div class="grid grid-cols-3 gap-2 {cls}">
	{#each tiles as x (x.key)}
		<div
			class="rounded-2xl px-3 py-2 {x.high ? '' : 'bg-surface-2'}"
			style:background={x.high ? 'color-mix(in oklab, var(--lm-warning) 14%, transparent)' : undefined}
		>
			<p class="text-xs font-medium {x.high ? 'text-warning' : 'text-muted'}">{x.label}</p>
			<p class="num mt-0.5 text-[15px] font-semibold {x.high ? 'text-warning' : ''}">
				{x.v === null ? '–' : fmt(x.v)}{#if x.v !== null}<span class="ml-0.5 text-xs font-medium {x.high ? '' : 'text-muted'}">{x.unit}</span>{/if}
			</p>
		</div>
	{/each}
</div>
