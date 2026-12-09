<script lang="ts">
	import { page } from '$app/state';
	import { CircleAlert, CircleCheck, Zap } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { overlayColor } from '#lib/components/vision/colors.js';
	import ScoreGrid from '#lib/components/me/ScoreGrid.svelte';
	import FeedbackThumbs from '#lib/components/coach/FeedbackThumbs.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import type { Analysis, Annotation, Improvement } from '#lib/api/types.js';
	import { fmt, fmtDate, t, tOr } from '#lib/i18n/i18n.svelte.js';

	const id = $derived(page.params.id ?? '');
	const analysis = $derived(resource(() => api.get<Analysis>(`/analyses/${id}`)));
	$effect(() => {
		analysis.load();
	});

	const a = $derived(analysis.data);
	let photoId = $state<string>('');
	$effect(() => {
		if (a && !a.photos.some((p) => p.id === photoId)) photoId = a.photos[0]?.id ?? '';
	});
	const photo = $derived(a?.photos.find((p) => p.id === photoId) ?? null);
	const allAnn = $derived<Annotation[]>((photo && a?.annotations?.[photo.id]) || []);
	const categories = $derived([...new Set(allAnn.map((x) => x.category ?? 'other'))]);
	let hidden = $state<string[]>([]);
	const shown = $derived(allAnn.filter((x) => !hidden.includes(x.category ?? 'other')));
	const markers = $derived(shown.filter((x) => x.category !== 'thirds' && x.category !== 'fifths'));
	let selectedId = $state<string | null>(null);

	function toggle(c: string) {
		hidden = hidden.includes(c) ? hidden.filter((x) => x !== c) : [...hidden, c];
	}

	const improvements = $derived.by(() => {
		const list = [...(a?.result.improvements ?? [])].sort((x, y) => x.priority - y.priority);
		return {
			softmax: list.filter((i) => i.kind !== 'professional'),
			professional: list.filter((i) => i.kind === 'professional')
		};
	});
	const thirds = $derived(a?.result.thirds);
	const thirdsTotal = $derived(thirds ? thirds.upper + thirds.middle + thirds.lower || 1 : 1);
	const priorityTone = { 1: 'energy', 2: 'warning', 3: 'neutral' } as const;
	const annTitle = (x: Annotation) => String(((x.payload ?? {}) as Record<string, unknown>).title ?? x.label);
</script>

{#snippet improvementList(items: Improvement[])}
	<ul class="flex flex-col gap-2">
		{#each items as imp, i (i)}
			<li class="rounded-[20px] bg-surface p-4">
				<div class="flex items-start justify-between gap-3">
					<p class="text-[15px] leading-snug font-semibold">{imp.title}</p>
					<Badge tone={priorityTone[imp.priority] ?? 'neutral'}>{t(`me.analysis.priority_${imp.priority}`)}</Badge>
				</div>
				<p class="mt-1.5 text-sm leading-relaxed text-muted">{imp.detail}</p>
				<p class="mt-2 text-xs text-subtle">{tOr(`me.area.${imp.area}`, imp.area)}{#if imp.timeframe}{' · '}{imp.timeframe}{/if}</p>
			</li>
		{/each}
	</ul>
{/snippet}

<Header title={t('me.analysis.title')} subtitle={a ? fmtDate(a.created_at, { day: 'numeric', month: 'long', year: 'numeric' }) : undefined} back="/me" />

{#if analysis.initial}
	<Skeleton class="aspect-[3/4] w-full" rounded="rounded-[22px]" />
	<Skeleton class="mt-4 h-36 w-full" rounded="rounded-[22px]" />
{:else if analysis.notFound}
	<EmptyState title={t('me.analysis.not_found')} />
{:else if analysis.error}
	<ErrorState error={analysis.error} onretry={() => analysis.load()} />
{:else if a}
	<div class="flex flex-col gap-6">
		{#if a.result.photo_quality && !a.result.photo_quality.ok}
			<div class="flex gap-3 rounded-[20px] bg-surface p-4" role="note">
				<CircleAlert size={18} class="mt-0.5 shrink-0 text-warning" />
				<div>
					<p class="text-sm font-semibold">{t('me.analysis.quality_title')}</p>
					<ul class="mt-1 list-disc pl-4 text-[13px] text-muted">
						{#each a.result.photo_quality.issues as issue, i (i)}<li>{issue}</li>{/each}
					</ul>
				</div>
			</div>
		{/if}

		<section class="flex flex-col gap-3">
			{#if a.photos.length > 1}
				<SegmentedControl
					label={t('me.analysis.photos')}
					options={a.photos.map((p) => ({ value: p.id, label: tOr(`me.photo_kind.${p.kind}`, p.kind) }))}
					bind:value={photoId}
				/>
			{/if}
			{#if photo}
				<VisionOverlay
					src={photo.url}
					width={photo.analysis_width}
					height={photo.analysis_height}
					annotations={shown}
					alt={t('me.analysis.photo_alt')}
					showLabels={false}
					bind:selectedId
				/>
			{/if}
			{#if categories.length}
				<div class="flex flex-wrap gap-2" role="group" aria-label={t('me.analysis.layers')}>
					{#each categories as c (c)}
						<button
							type="button"
							aria-pressed={!hidden.includes(c)}
							class="inline-flex min-h-9 items-center gap-1.5 rounded-full px-3 text-[13px] font-medium transition-colors {hidden.includes(c)
								? 'bg-transparent text-subtle ring-1 ring-border ring-inset'
								: 'bg-surface-2 text-text'}"
							onclick={() => toggle(c)}
						>
							<span class="size-2 rounded-full" style:background={hidden.includes(c) ? 'var(--lm-subtle)' : overlayColor(c)}></span>
							{tOr(`me.layer.${c}`, c)}
						</button>
					{/each}
				</div>
			{/if}
			{#if markers.length}
				<ul class="divide-y divide-border overflow-hidden rounded-[20px] bg-surface" aria-label={t('vision.list')}>
					{#each markers as m (m.id)}
						<li>
							<button
								type="button"
								class="flex min-h-12 w-full items-center gap-3 px-4 py-2.5 text-left text-[14px] {selectedId === m.id ? 'bg-surface-2' : ''}"
								aria-pressed={selectedId === m.id}
								onclick={() => (selectedId = selectedId === m.id ? null : m.id)}
							>
								<span class="size-2 shrink-0 rounded-full" style:background={overlayColor(m.category)}></span>
								<span class="flex-1">{annTitle(m)}</span>
								<span class="text-xs text-muted">{tOr(`me.layer.${m.category}`, m.category ?? '')}</span>
							</button>
						</li>
					{/each}
				</ul>
			{/if}
		</section>

		<ScoreGrid scores={a.scores} tier={a.result.tier} />

		<section class="rounded-[var(--radius-card)] bg-surface p-4">
			<div class="flex items-center justify-between gap-3">
				<h2 class="text-[17px] font-semibold">{t('me.analysis.summary')}</h2>
				{#if a.result.face_shape}<Badge tone="trend">{t('me.analysis.face_shape', { shape: tOr(`me.shape.${a.result.face_shape}`, a.result.face_shape) })}</Badge>{/if}
			</div>
			<p class="mt-2 text-[15px] leading-relaxed text-muted">{a.result.summary}</p>
			{#if thirds}
				<h3 class="mt-5 text-[13px] font-medium text-muted">{t('me.analysis.thirds')}</h3>
				<div class="mt-2 flex h-7 w-full gap-0.5" role="img" aria-label={t('me.analysis.thirds_summary', { u: fmt((thirds.upper / thirdsTotal) * 100), m: fmt((thirds.middle / thirdsTotal) * 100), l: fmt((thirds.lower / thirdsTotal) * 100) })}>
					{#each [['upper', thirds.upper, 100], ['middle', thirds.middle, 70], ['lower', thirds.lower, 45]] as const as [k, v, mix] (k)}
						<div
							class="flex items-center rounded-[4px] px-2 text-[11px] font-semibold text-white"
							style:flex-grow={v}
							style:background="color-mix(in oklab, var(--lm-trend) {mix}%, var(--lm-surface-3))"
						>
							{fmt((v / thirdsTotal) * 100)}%
						</div>
					{/each}
				</div>
				<div class="mt-1.5 flex justify-between text-xs text-muted">
					<span>{t('me.analysis.upper')}</span><span>{t('me.analysis.middle')}</span><span>{t('me.analysis.lower')}</span>
				</div>
				<p class="mt-1 text-xs text-subtle">{t('me.analysis.thirds_note')}</p>
			{/if}
		</section>

		{#if a.result.strengths?.length}
			<section>
				<h2 class="mb-2 px-1 text-[17px] font-semibold">{t('me.analysis.strengths')}</h2>
				<ul class="flex flex-col gap-2">
					{#each a.result.strengths as s, i (i)}
						<li class="flex gap-3 rounded-[20px] bg-surface p-4">
							<CircleCheck size={18} class="mt-0.5 shrink-0 text-positive" />
							<div>
								<p class="text-[15px] font-semibold">{s.title}</p>
								<p class="mt-1 text-sm leading-relaxed text-muted">{s.detail}</p>
							</div>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		{#if a.result.quick_wins?.length}
			<section class="rounded-[var(--radius-card)] bg-surface p-4">
				<h2 class="flex items-center gap-2 text-[17px] font-semibold"><Zap size={17} class="text-fat" />{t('me.analysis.quick_wins')}</h2>
				<ul class="mt-3 flex flex-col gap-2">
					{#each a.result.quick_wins as w, i (i)}
						<li class="flex gap-3 text-[15px] leading-snug">
							<span class="num mt-px w-5 shrink-0 text-muted">{i + 1}</span><span>{w}</span>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		{#if improvements.softmax.length}
			<section>
				<h2 class="px-1 text-[17px] font-semibold">{t('me.analysis.softmax')}</h2>
				<p class="mb-2 px-1 text-[13px] text-muted">{t('me.analysis.softmax_sub')}</p>
				{@render improvementList(improvements.softmax)}
			</section>
		{/if}
		{#if improvements.professional.length}
			<section>
				<h2 class="px-1 text-[17px] font-semibold">{t('me.analysis.professional')}</h2>
				<p class="mb-2 px-1 text-[13px] text-muted">{t('me.analysis.professional_sub')}</p>
				{@render improvementList(improvements.professional)}
			</section>
		{/if}

		<div class="flex items-center justify-between rounded-[20px] bg-surface px-4 py-2">
			<span class="text-sm text-muted">{t('me.analysis.feedback')}</span>
			<FeedbackThumbs targetKind="analysis" targetId={a.id} />
		</div>
		<p class="px-1 text-xs leading-relaxed text-subtle">{t('me.analysis.disclaimer')}</p>
	</div>
{/if}
