<script lang="ts">
	// Compact "P 32 · C 40 · F 12" line with colored dots (text stays in text ink).
	// `limits` appends sugar and sodium (plain values; warning ink only when high for one meal, hidden when unknown).
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import type { Macros } from '#lib/api/types.js';
	import { NUTRIENT_UNIT, isHigh, nutrientValue, type LimitKind } from './util.js';

	let { m, fiber = false, limits = false, class: cls = '' }: { m: Macros; fiber?: boolean; limits?: boolean; class?: string } = $props();
	const extra = $derived(
		limits
			? (['sugar', 'sodium'] as LimitKind[]).flatMap((kind) => {
					const v = nutrientValue(m, kind);
					return v === null ? [] : [{ kind, v, high: isHigh(v, kind) }];
				})
			: []
	);
	const parts = $derived([
		{ k: 'macro.p', v: m.protein_g, c: 'var(--lm-protein)' },
		{ k: 'macro.c', v: m.carbs_g, c: 'var(--lm-carbs)' },
		{ k: 'macro.f', v: m.fat_g, c: 'var(--lm-fat)' }
	]);
</script>

<span class="num inline-flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-xs text-muted {cls}">
	{#each parts as p (p.k)}
		<span class="inline-flex items-center gap-1">
			<span class="size-1.5 rounded-full" style:background={p.c} aria-hidden="true"></span>{t(p.k)}
			<span class="font-medium text-text">{fmt(p.v)}</span>g
		</span>
	{/each}
	{#if fiber}
		<span class="inline-flex items-center gap-1">{t('macro.fiber')} <span class="font-medium text-text">{fmt(m.fiber_g)}</span>g</span>
	{/if}
	{#each extra as x (x.kind)}
		<span class="inline-flex items-center gap-1 {x.high ? 'text-warning' : ''}">
			{t(`nutrition.${x.kind}`)}
			<span class="font-medium {x.high ? '' : 'text-text'}">{fmt(x.v)}</span>{NUTRIENT_UNIT[x.kind]}
		</span>
	{/each}
</span>
