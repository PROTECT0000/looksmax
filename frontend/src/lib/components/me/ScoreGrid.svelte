<script lang="ts">
	// Overall + potential as hero numbers, every sub-score as a tile with a /10 meter.
	import Ring from '#lib/components/charts/Ring.svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import TierCard from './TierCard.svelte';
	import type { Scores, TierInfo } from '#lib/api/types.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';

	let { scores, delta, tier }: { scores: Scores; delta?: Partial<Scores> | null; tier?: TierInfo | null } = $props();
	const keys = ['skin', 'jawline', 'hair', 'grooming', 'facial_leanness', 'symmetry'] as const;

	function d(k: keyof Scores) {
		const v = delta?.[k];
		return typeof v === 'number' && v !== 0 ? v : null;
	}
</script>

{#snippet deltaTag(v: number | null)}
	{#if v !== null}
		<span class="num ml-1 text-xs font-medium {v > 0 ? 'text-positive' : 'text-negative'}">{v > 0 ? '+' : '−'}{fmt(Math.abs(v), 1)}</span>
	{/if}
{/snippet}

<div class="flex flex-col gap-3">
	<div class="flex items-center gap-5 rounded-[var(--radius-card)] bg-surface p-4">
		<Ring value={scores.overall} max={10} digits={1} size={112} stroke={9} color="var(--lm-trend)" label={t('me.score.overall')}>
			{#snippet center()}
				<div class="flex flex-col items-center leading-none">
					<span class="num text-[30px] font-semibold tracking-tight">{fmt(scores.overall, 1)}</span>
					<span class="mt-1 text-[11px] font-medium text-muted">{t('me.score.overall')}</span>
				</div>
			{/snippet}
		</Ring>
		<div class="flex min-w-0 flex-col gap-3">
			<div>
				<p class="text-[13px] font-medium text-muted">{t('me.score.overall')}</p>
				<p class="num text-[32px] leading-none font-semibold tracking-tight">
					{fmt(scores.overall, 1)}<span class="ml-1 text-[13px] font-medium tracking-normal text-muted">{t('unit.per_10')}</span>{@render deltaTag(d('overall'))}
				</p>
			</div>
			<div>
				<p class="text-[13px] font-medium text-muted">{t('me.score.potential')}</p>
				<p class="num text-2xl leading-none font-semibold tracking-tight">
					{fmt(scores.potential, 1)}<span class="ml-1 text-[13px] font-medium tracking-normal text-muted">{t('unit.per_10')}</span>
				</p>
			</div>
		</div>
	</div>
	{#if tier}<TierCard {tier} overall={scores.overall} potential={scores.potential} />{/if}
	<div class="grid grid-cols-2 gap-3">
		{#each keys as k (k)}
			<div class="rounded-[20px] bg-surface p-4">
				<p class="text-[13px] font-medium text-muted">{t(`me.score.${k}`)}</p>
				<p class="num mt-1 text-2xl leading-none font-semibold tracking-tight">{fmt(scores[k] ?? 0, 1)}{@render deltaTag(d(k))}</p>
				<ProgressBar value={(scores[k] ?? 0) / 10} color="var(--lm-trend)" height={4} class="mt-3" label={t(`me.score.${k}`)} />
			</div>
		{/each}
	</div>
</div>
