<script lang="ts">
	import { Brain, ChartLine, Droplets, Flame, ScanFace, Scissors, Search, Settings } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import ListRow from '#lib/components/ui/ListRow.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { session } from '#lib/api/session.svelte.js';
	import type { AnalysisSummary, TodayTasks } from '#lib/api/types.js';
	import { fmt, fmtDate, t } from '#lib/i18n/i18n.svelte.js';

	const today = resource(() => api.get<TodayTasks>('/tasks/today'));
	const analyses = resource(() => api.get<AnalysisSummary[]>('/analyses', { query: { kind: 'face' } }));
	$effect(() => {
		today.load();
		analyses.load();
	});

	const latest = $derived(
		[...(analyses.data ?? [])].filter((a) => a.scores).sort((a, b) => b.created_at.localeCompare(a.created_at))[0] ?? null
	);
	const initials = $derived(
		(session.user?.display_name || session.user?.email || '?')
			.split(/\s+/)
			.map((w) => w[0])
			.slice(0, 2)
			.join('')
			.toUpperCase()
	);
	const subScores = ['skin', 'jawline', 'hair', 'grooming'] as const;

	const rows = [
		{ href: '/me/progress', key: 'progress', icon: ChartLine },
		{ href: '/me/skin', key: 'skin', icon: Droplets },
		{ href: '/me/hair', key: 'hair', icon: Scissors },
		{ href: '/me/memory', key: 'memory', icon: Brain },
		{ href: '/me/search', key: 'search', icon: Search }
	];
</script>

<Header back="/today" title={t('nav.me')}>
	{#snippet actions()}
		<IconButton label={t('me.settings.title')} href="/me/settings"><Settings size={20} /></IconButton>
	{/snippet}
</Header>

<section class="mb-4 flex items-center gap-4 rounded-[var(--radius-card)] bg-surface p-4">
	<div class="grid size-14 shrink-0 place-items-center rounded-full bg-surface-3 text-lg font-semibold">{initials}</div>
	<div class="min-w-0 flex-1">
		<p class="truncate text-[17px] font-semibold">{session.user?.display_name || t('me.no_name')}</p>
		<p class="truncate text-[13px] text-muted">{session.user?.email}</p>
		{#if today.data}
			<div class="mt-2 flex items-center gap-3">
				<span class="num inline-flex items-center gap-1 text-[13px] font-medium"><Flame size={14} class="text-energy" />{t('streak.days', { n: today.data.streak })}</span>
				<span class="num text-[13px] font-medium">{t('level.label', { level: today.data.level })}</span>
			</div>
			<ProgressBar value={today.data.level_progress} height={4} class="mt-2" label={t('level.label', { level: today.data.level })} />
		{/if}
	</div>
</section>

<section class="mb-6 rounded-[var(--radius-card)] bg-surface p-4">
	<div class="flex items-center justify-between">
		<h2 class="text-[13px] font-medium text-muted">{t('me.latest_analysis')}</h2>
		{#if latest}<span class="text-xs text-subtle">{fmtDate(latest.created_at, { day: 'numeric', month: 'short', year: 'numeric' })}</span>{/if}
	</div>
	{#if analyses.initial}
		<Skeleton class="mt-3 h-28 w-full" rounded="rounded-2xl" />
	{:else if latest && latest.scores}
		<a href="/me/analysis/{latest.id}" class="mt-3 flex items-center gap-4">
			<Ring value={latest.scores.overall} max={10} digits={1} size={96} stroke={8} color="var(--lm-trend)" label={t('me.score.overall')} />
			<div class="grid min-w-0 flex-1 grid-cols-2 gap-x-4 gap-y-2">
				{#each subScores as k (k)}
					<div>
						<p class="text-xs text-muted">{t(`me.score.${k}`)}</p>
						<p class="num text-[17px] font-semibold">{fmt(latest.scores[k], 1)}</p>
					</div>
				{/each}
			</div>
		</a>
		<Button href="/me/analysis/{latest.id}" variant="secondary" size="sm" block class="mt-4">{t('me.view_report')}</Button>
	{:else}
		<div class="mt-3 flex items-center gap-3">
			<span class="grid size-11 shrink-0 place-items-center rounded-full bg-surface-2 text-muted"><ScanFace size={20} /></span>
			<p class="flex-1 text-sm text-muted">{t('me.no_analysis')}</p>
		</div>
		<Button href="/me/progress" variant="secondary" size="sm" block class="mt-4">{t('me.start_analysis')}</Button>
	{/if}
</section>

<ListGroup>
	{#each rows as r (r.key)}
		{@const Icon = r.icon}
		<ListRow href={r.href} title={t(`me.nav.${r.key}`)} subtitle={t(`me.nav.${r.key}_sub`)}>
			{#snippet leading()}
				<span class="grid size-9 place-items-center rounded-full bg-surface-2"><Icon size={18} /></span>
			{/snippet}
		</ListRow>
	{/each}
</ListGroup>
<ListGroup class="mt-4">
	<ListRow href="/me/settings" title={t('me.settings.title')}>
		{#snippet leading()}
			<span class="grid size-9 place-items-center rounded-full bg-surface-2"><Settings size={18} /></span>
		{/snippet}
	</ListRow>
</ListGroup>
