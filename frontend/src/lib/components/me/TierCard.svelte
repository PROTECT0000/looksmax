<script lang="ts">
	// Tier badge + ladder: where the user stands now (filled) and their realistic potential (outlined).
	import { ArrowRight } from '@lucide/svelte';
	import type { TierInfo } from '#lib/api/types.js';
	import { fmt, t, tOr } from '#lib/i18n/i18n.svelte.js';

	let { tier, overall, potential }: { tier: TierInfo; overall: number; potential: number } = $props();

	const cur = $derived(tier.current);
	const pot = $derived(tier.potential);
	const improves = $derived(pot.rank > cur.rank);
	// Marker position inside the 1-10 range for the exact score.
	const pos = (v: number) => `${Math.min(100, Math.max(0, ((v - 1) / 9) * 100))}%`;
</script>

<section class="rounded-[var(--radius-card)] bg-surface p-4" aria-label={t('tier.title')}>
	<div class="flex items-start justify-between gap-3">
		<div class="min-w-0">
			<p class="text-[13px] font-medium text-muted">{t('tier.title')}</p>
			<p class="mt-0.5 text-[28px] leading-none font-semibold tracking-tight">{cur.label}</p>
			<p class="mt-1.5 text-[13px] leading-snug text-muted">{tOr(`tier.desc.${cur.code}`, '')}</p>
		</div>
		{#if improves}
			<div class="shrink-0 text-right">
				<p class="text-[13px] font-medium text-muted">{t('tier.potential')}</p>
				<p class="mt-0.5 flex items-center justify-end gap-1 text-[17px] leading-none font-semibold text-trend">
					<ArrowRight size={15} />{pot.label}
				</p>
				<p class="num mt-1.5 text-[12px] text-muted">{fmt(overall, 1)} → {fmt(potential, 1)}</p>
			</div>
		{/if}
	</div>

	<!-- Ladder: one segment per tier, widths proportional to the score range each tier covers. -->
	<div class="mt-5">
		<div class="relative">
			<div class="flex h-2.5 gap-[3px]">
				{#each tier.ladder as rung (rung.code)}
					{@const isCur = rung.rank === cur.rank}
					{@const isPot = improves && rung.rank === pot.rank}
					<div
						class="h-full rounded-full {isCur ? 'bg-trend' : isPot ? 'bg-trend/25 ring-1 ring-trend ring-inset' : rung.rank < cur.rank ? 'bg-surface-3' : 'bg-surface-2'}"
						style:flex-grow={rung.max - rung.min + 0.1}
						title="{rung.label} {fmt(rung.min, 1)}–{fmt(rung.max, 1)}"
					></div>
				{/each}
			</div>
			<span
				class="absolute top-1/2 size-4 -translate-x-1/2 -translate-y-1/2 rounded-full border-[3px] border-surface bg-text"
				style:left={pos(overall)}
				aria-hidden="true"
			></span>
		</div>
		<div class="mt-2 flex text-[10px] font-medium text-subtle">
			{#each tier.ladder as rung (rung.code)}
				<span class="truncate text-center {rung.rank === cur.rank ? 'text-text' : improves && rung.rank === pot.rank ? 'text-trend' : ''}" style:flex-grow={rung.max - rung.min + 0.1} style:flex-basis="0">
					{rung.rank === cur.rank || (improves && rung.rank === pot.rank) || rung.rank === 1 || rung.rank === tier.ladder.length ? rung.label : ''}
				</span>
			{/each}
		</div>
	</div>
	<p class="mt-3 text-[12px] leading-relaxed text-subtle">{t('tier.note')}</p>
</section>
