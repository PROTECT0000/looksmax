<script lang="ts">
	import { Trophy } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import StatTile from '#lib/components/ui/StatTile.svelte';
	import BarChart from '#lib/components/charts/BarChart.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { fmt, fmtDate, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import type { PersonalRecord, WorkoutHistory } from '#lib/api/types.js';

	const history = resource(() => api.get<WorkoutHistory>('/workout/history', { query: { days: 56 } }));
	const prs = resource(() => api.get<PersonalRecord[]>('/workout/prs'));
	$effect(() => {
		history.load();
		prs.load();
	});

	const weeks = $derived(
		(history.data?.weekly ?? []).map((w) => ({
			key: w.week_start,
			label: fmtDate(w.week_start, { day: 'numeric', month: 'numeric' }),
			title: t('train.week_of', { date: fmtDate(w.week_start, { day: 'numeric', month: 'short' }) }),
			value: w.volume_kg
		}))
	);
	const avg = $derived(weeks.length ? weeks.reduce((a, w) => a + w.value, 0) / weeks.length : null);
	const totalSessions = $derived(history.data?.sessions.length ?? 0);
	const totalVolume = $derived(history.data?.sessions.reduce((a, s) => a + s.volume_kg, 0) ?? 0);

	function prValue(pr: PersonalRecord) {
		if (pr.metric === 'reps') return `${fmt(pr.value)} ${t('unit.reps')}`;
		return `${fmt(pr.value, pr.value % 1 ? 1 : 0)} ${t('unit.kg')}`;
	}
</script>

<Header title={t('train.history')} back="/train" subtitle={t('train.last_8_weeks')} />

<div class="flex flex-col gap-4">
	<Card>
		{#if history.initial}
			<Skeleton class="h-52 w-full" />
		{:else if history.error && !history.data}
			<ErrorState error={history.error} onretry={() => history.load()} />
		{:else}
			<div class="mb-4 flex gap-6">
				<StatTile size="sm" label={t('train.sessions')} value={totalSessions} />
				<StatTile size="sm" label={t('train.total_volume')} value={totalVolume} unit={t('unit.kg')} />
			</div>
			<BarChart bars={weeks} label={t('train.weekly_volume')} unit={t('unit.kg')} target={avg} />
			{#if avg}
				<p class="mt-2 flex items-center gap-1.5 text-xs text-muted">
					<span class="h-0 w-3 border-t-[1.5px] border-dashed border-text opacity-70"></span>{t('train.avg_volume', { kg: fmt(avg) })}
				</p>
			{/if}
		{/if}
	</Card>

	<section aria-labelledby="pr-h">
		<h2 id="pr-h" class="mb-2 px-1 text-xl font-semibold tracking-tight">{t('train.prs')}</h2>
		{#if prs.initial}
			<Skeleton class="h-40 w-full" rounded="rounded-[22px]" />
		{:else if prs.error && !prs.data}
			<Card><ErrorState error={prs.error} onretry={() => prs.load()} /></Card>
		{:else if !prs.data?.length}
			<Card><EmptyState icon={Trophy} title={t('train.no_prs')} body={t('train.no_prs_body')} /></Card>
		{:else}
			<ul class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
				{#each prs.data as pr, i (i)}
					<li class="flex min-h-14 items-center gap-3 px-4 py-3">
						<Trophy size={18} class="shrink-0 text-fat" aria-hidden="true" />
						<div class="min-w-0 flex-1">
							<p class="truncate text-[15px] font-medium">{pr.exercise.name}</p>
							<p class="text-xs text-muted">{tOr(`train.metric_${pr.metric}`, pr.metric)} · {fmtDate(pr.achieved_at, { day: 'numeric', month: 'short', year: 'numeric' })}</p>
						</div>
						<span class="num shrink-0 text-[15px] font-semibold">{prValue(pr)}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</section>

	<section aria-labelledby="sess-h">
		<h2 id="sess-h" class="mb-2 px-1 text-xl font-semibold tracking-tight">{t('train.sessions')}</h2>
		{#if history.data?.sessions.length}
			<ul class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
				{#each [...history.data.sessions].sort((a, b) => b.date.localeCompare(a.date)) as s (s.id)}
					<li class="flex min-h-14 items-center gap-3 px-4 py-3">
						<div class="min-w-0 flex-1">
							<p class="truncate text-[15px] font-medium">{s.name || t('train.free_session')}</p>
							<p class="text-xs text-muted">{fmtDate(s.date, { weekday: 'short', day: 'numeric', month: 'short' })}</p>
						</div>
						<span class="num shrink-0 text-right text-[13px]">
							<span class="block font-semibold">{fmt(s.volume_kg)} {t('unit.kg')}</span>
							<span class="block text-xs text-muted">{t('train.n_sets', { n: s.sets })}</span>
						</span>
					</li>
				{/each}
			</ul>
		{:else if history.data}
			<Card><p class="py-4 text-center text-sm text-muted">{t('train.no_history')}</p></Card>
		{/if}
	</section>
</div>
