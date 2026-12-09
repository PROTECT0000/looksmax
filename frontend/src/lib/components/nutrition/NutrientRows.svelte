<script lang="ts">
	// Fiber / sugar / sodium rows styled exactly like MacroBar's "targets" rows. Fiber is a target; sugar and sodium are
	// daily limits (maximums, not goals): "0 / max 50 g", and the bar stays neutral, turns warning from 80% of the limit
	// and negative when over (never the positive color). Missing values count as 0 consumed.
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import type { Macros, Targets } from '#lib/api/types.js';
	import { NUTRIENT_UNIT, limitState, limitsOf, nutrientValue, type LimitKind, type LimitState } from './util.js';

	type Key = 'fiber' | LimitKind;
	let { totals, targets, keys, class: cls = '' }: { totals: Macros; targets: Targets; keys: Key[]; class?: string } = $props();

	const BAR: Record<LimitState, string> = { unknown: 'var(--lm-muted)', ok: 'var(--lm-muted)', near: 'var(--lm-warning)', over: 'var(--lm-negative)' };
	const TEXT: Record<LimitState, string> = { unknown: 'text-text', ok: 'text-text', near: 'text-warning', over: 'text-negative' };

	const limits = $derived(limitsOf(targets));
	const rows = $derived(
		keys.map((key) => {
			if (key === 'fiber') return { key, name: t('macro.fiber'), v: totals.fiber_g || 0, max: targets.fiber_g, unit: 'g', state: 'ok' as LimitState, limit: false };
			const v = nutrientValue(totals, key) ?? 0;
			return { key, name: t(`nutrition.${key}`), v, max: limits[key], unit: NUTRIENT_UNIT[key], state: limitState(v, limits[key]), limit: true };
		})
	);
</script>

<div class="flex flex-col gap-3 {cls}">
	{#each rows as r (r.key)}
		<div>
			<div class="flex items-baseline justify-between text-[13px]">
				<span class="flex items-center gap-1.5 font-medium">
					<span class="size-2 rounded-full bg-subtle" aria-hidden="true"></span>{r.name}
				</span>
				<span class="num text-muted">
					<span class="font-semibold {TEXT[r.state]}">{fmt(r.v)}</span>{#if r.max}{' / '}{#if r.limit}{t('nutrition.limit_max')}{' '}{/if}{fmt(r.max)}{/if}
					{r.unit}
				</span>
			</div>
			<div class="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
				<div
					class="h-full rounded-full transition-[width] duration-500 ease-[var(--ease-out-quint)]"
					style:width="{r.max ? Math.min(1, r.v / r.max) * 100 : 0}%"
					style:background={BAR[r.state]}
				></div>
			</div>
		</div>
	{/each}
</div>
