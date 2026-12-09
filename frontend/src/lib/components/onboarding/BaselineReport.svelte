<script lang="ts">
	import TierCard from '#lib/components/me/TierCard.svelte';
	// Baseline report summary shown at the end of onboarding.
	import { ThumbsUp, Zap } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { fmt, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import type { Analysis, Scores } from '#lib/api/types.js';

	let { analysis }: { analysis: Analysis } = $props();

	const sub: (keyof Scores)[] = ['skin', 'jawline', 'hair', 'grooming', 'facial_leanness', 'symmetry'];
	const front = $derived(analysis.photos.find((p) => p.kind === 'face_front') ?? analysis.photos[0]);
	const anns = $derived(front ? (analysis.annotations?.[front.id] ?? []) : []);
	let selectedId = $state<string | null>(null);
</script>

<div class="flex flex-col gap-4">
	<Card class="flex items-center gap-5 p-5">
		<Ring value={analysis.scores.overall} max={10} digits={1} size={112} stroke={9} color="var(--lm-trend)" label={t('onboarding.report.overall')}>
			{#snippet center()}
				<div class="flex flex-col items-center leading-none">
					<span class="num text-[30px] font-semibold tracking-tight">{fmt(analysis.scores.overall, 1)}</span>
					<span class="mt-1 text-xs font-medium text-muted">{t('unit.per_10')}</span>
				</div>
			{/snippet}
		</Ring>
		<div class="flex min-w-0 flex-col gap-3">
			<div>
				<p class="text-[13px] font-medium text-muted">{t('onboarding.report.overall')}</p>
				{#if analysis.result.face_shape}
					<p class="mt-0.5 text-[15px] font-semibold">{t('onboarding.report.face_shape', { shape: tOr(`onboarding.shape.${analysis.result.face_shape}`, analysis.result.face_shape) })}</p>
				{/if}
			</div>
			<div>
				<p class="text-[13px] font-medium text-muted">{t('onboarding.report.potential')}</p>
				<p class="num mt-0.5 flex items-baseline gap-1 text-2xl leading-none font-semibold tracking-tight">
					{fmt(analysis.scores.potential, 1)}<span class="text-[13px] font-medium tracking-normal text-muted">{t('unit.per_10')}</span>
				</p>
			</div>
		</div>
	</Card>

	{#if analysis.result.tier}
		<TierCard tier={analysis.result.tier} overall={analysis.scores.overall} potential={analysis.scores.potential} />
	{/if}

	{#if front}
		<VisionOverlay
			src={front.url}
			width={front.analysis_width}
			height={front.analysis_height}
			annotations={anns}
			alt={t('onboarding.report.photo_alt')}
			showLabels={false}
			bind:selectedId
		/>
	{/if}

	<Card>
		<div class="grid grid-cols-2 gap-x-5 gap-y-4">
			{#each sub as k (k)}
				<div>
					<div class="flex items-baseline justify-between">
						<span class="text-[13px] font-medium text-muted">{t(`onboarding.score.${k}`)}</span>
						<span class="num text-[15px] font-semibold">{fmt(analysis.scores[k], 1)}</span>
					</div>
					<ProgressBar value={analysis.scores[k] / 10} color="var(--lm-trend)" height={4} class="mt-1.5" label={t(`onboarding.score.${k}`)} />
				</div>
			{/each}
		</div>
	</Card>

	{#if analysis.result.summary}
		<p class="px-1 text-[15px] leading-relaxed">{analysis.result.summary}</p>
	{/if}

	{#if analysis.result.strengths?.length}
		<Card>
			<h2 class="flex items-center gap-2 text-[15px] font-semibold"><ThumbsUp size={16} class="text-trend" />{t('onboarding.report.strengths')}</h2>
			<ul class="mt-3 flex flex-col gap-3">
				{#each analysis.result.strengths.slice(0, 3) as s, i (i)}
					<li>
						<p class="text-[15px] font-medium">{s.title}</p>
						<p class="mt-0.5 text-[13px] leading-relaxed text-muted">{s.detail}</p>
					</li>
				{/each}
			</ul>
		</Card>
	{/if}

	{#if analysis.result.quick_wins?.length}
		<Card>
			<h2 class="flex items-center gap-2 text-[15px] font-semibold"><Zap size={16} class="text-fat" />{t('onboarding.report.quick_wins')}</h2>
			<ul class="mt-3 flex flex-col gap-2.5">
				{#each analysis.result.quick_wins as w, i (i)}
					<li class="flex gap-3 text-[14px] leading-snug">
						<span class="num grid size-6 shrink-0 place-items-center rounded-full bg-surface-2 text-xs font-semibold">{i + 1}</span>
						<span class="pt-0.5">{w}</span>
					</li>
				{/each}
			</ul>
		</Card>
	{/if}
</div>
