<script lang="ts">
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import { Info, Library, RefreshCw, Scissors } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import BarberCard from '#lib/components/me/hair/BarberCard.svelte';
	import StyleLibrary from '#lib/components/me/hair/StyleLibrary.svelte';
	import HairTryOn from '#lib/components/me/hair/HairTryOn.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import type { HairRecommendations } from '#lib/api/types.js';
	import { fmt, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	const recs = resource(() => api.get<HairRecommendations>('/hair/recommendations'));
	$effect(() => {
		recs.load();
	});
	const r = $derived(recs.data);
	const styles = $derived([...(r?.styles ?? [])].sort((a, b) => b.fit_score - a.fit_score));
	let selected = $state(0);
	const current = $derived(styles[selected] ?? styles[0]);

	let libraryOpen = $state(false);
	const job = new JobRunner<unknown>();
	let genOpen = $state(false);
	async function generate() {
		genOpen = true;
		await job.run(() => api.post('/hair/recommendations'));
		if (job.status === 'done') {
			genOpen = false;
			job.reset();
			selected = 0;
			toast.success(t('me.hair.ready'));
			recs.load();
		}
	}
	const stages = $derived([
		{ key: 'profile', label: t('me.hair.stage_profile') },
		{ key: 'matching', label: t('me.hair.stage_matching') },
		{ key: 'writing', label: t('me.hair.stage_writing') }
	]);
</script>

<Header title={t('me.hair.title')} back="/me">
	{#snippet actions()}
		<IconButton label={t('me.hair.library')} onclick={() => (libraryOpen = true)}><Library size={19} /></IconButton>
		{#if r}<IconButton label={t('common.regenerate')} onclick={generate}><RefreshCw size={18} /></IconButton>{/if}
	{/snippet}
</Header>

{#if recs.initial}
	<Skeleton class="h-11 w-full" rounded="rounded-full" />
	<Skeleton class="mt-4 h-72 w-full" rounded="rounded-[24px]" />
{:else if recs.notFound}
	<EmptyState icon={Scissors} title={t('me.hair.empty_title')} body={t('me.hair.empty_body')} class="rounded-[var(--radius-card)] bg-surface">
		{#snippet action()}
			<Button onclick={generate}><AiSparkle size={16} />{t('me.hair.generate')}</Button>
		{/snippet}
	</EmptyState>
	<Button variant="secondary" block class="mt-4" onclick={() => (libraryOpen = true)}><Library size={17} />{t('me.hair.library')}</Button>
{:else if recs.error}
	<ErrorState error={recs.error} onretry={() => recs.load()} />
{:else if r && current}
	<div class="flex flex-col gap-6">
		<div class="no-scrollbar -mx-4 flex gap-2 overflow-x-auto px-4" role="tablist" aria-label={t('me.hair.styles')}>
			{#each styles as s, i (s.hairstyle.id)}
				<button
					type="button"
					role="tab"
					aria-selected={i === selected}
					class="flex min-h-11 shrink-0 items-center gap-2 rounded-full pr-2 pl-4 text-[14px] font-medium {i === selected ? 'bg-inverse text-inverse-text' : 'bg-surface-2'}"
					onclick={() => (selected = i)}
				>
					{s.hairstyle.name}
					<span class="num rounded-full px-2 py-0.5 text-xs font-semibold {i === selected ? 'bg-inverse-text/10' : 'bg-surface-3'}">{fmt(s.fit_score, 1)}</span>
				</button>
			{/each}
		</div>

		<section class="rounded-[var(--radius-card)] bg-surface p-4">
			<div class="flex items-start justify-between gap-3">
				<h2 class="text-[22px] leading-tight font-semibold tracking-tight">{current.hairstyle.name}</h2>
				<p class="num shrink-0 text-right">
					<span class="text-[28px] leading-none font-semibold">{fmt(current.fit_score, 1)}</span><span class="text-[13px] text-muted">{t('unit.per_10')}</span>
					<span class="block text-[11px] text-muted">{t('me.hair.fit')}</span>
				</p>
			</div>
			<p class="mt-2 text-[15px] leading-relaxed text-muted">{current.why}</p>
			<div class="mt-3 flex flex-wrap gap-1.5">
				{#if current.hairstyle.maintenance}<Badge tone="neutral">{t('me.hair.maintenance', { level: tOr(`me.hair.maint.${current.hairstyle.maintenance}`, current.hairstyle.maintenance) })}</Badge>{/if}
				{#each current.hairstyle.tags ?? [] as tag (tag)}<Badge tone="neutral" dot={false}>{tag}</Badge>{/each}
			</div>
			{#key current.hairstyle.id}<HairTryOn styleId={current.hairstyle.id} styleName={current.hairstyle.name} class="mt-4" />{/key}
		</section>

		<BarberCard card={current.barber_card} styleName={current.hairstyle.name} />

		{#if current.styling}
			<section class="rounded-[var(--radius-card)] bg-surface p-4">
				<h2 class="text-[17px] font-semibold">{t('me.hair.styling')}</h2>
				<p class="mt-2 text-[15px] leading-relaxed whitespace-pre-line text-muted">{current.styling}</p>
			</section>
		{/if}

		{#if r.routine?.length}
			<section>
				<h2 class="mb-2 px-1 text-[17px] font-semibold">{t('me.hair.routine')}</h2>
				<ul class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
					{#each r.routine as step, i (i)}
						<li class="px-4 py-3">
							<div class="flex items-baseline justify-between gap-3">
								<p class="text-[15px] font-semibold">{step.title}</p>
								<span class="shrink-0 text-xs text-muted">{step.frequency}</span>
							</div>
							<p class="mt-1 text-[13px] leading-relaxed text-muted">{step.detail}</p>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		{#if r.hairline_note}
			<div class="flex gap-3 rounded-[20px] bg-surface p-4" role="note">
				<Info size={18} class="mt-0.5 shrink-0 text-muted" />
				<div>
					<p class="text-sm font-semibold">{t('me.hair.hairline')}</p>
					<p class="mt-1 text-[13px] leading-relaxed text-muted">{r.hairline_note}</p>
				</div>
			</div>
		{/if}
	</div>
{/if}

<StyleLibrary bind:open={libraryOpen} />

<BottomSheet bind:open={genOpen} title={t('me.hair.generate')} dismissible={job.status !== 'running'}>
	<div class="py-2"><JobProgress {job} {stages} onretry={generate} /></div>
</BottomSheet>
