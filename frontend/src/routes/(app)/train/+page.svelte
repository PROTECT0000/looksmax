<script lang="ts">
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import { goto } from '$app/navigation';
	import { ChevronRight, Dumbbell, History, Play, RefreshCw, Search, Timer } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import StatTile from '#lib/components/ui/StatTile.svelte';
	import BarChart from '#lib/components/charts/BarChart.svelte';
	import GenerateProgramSheet from '#lib/components/train/GenerateProgramSheet.svelte';
	import ExerciseSheet from '#lib/components/train/ExerciseSheet.svelte';
	import SwapSheet from '#lib/components/train/SwapSheet.svelte';
	import { muscles, repRange } from '#lib/components/train/util.js';
	import { api } from '#lib/api/client.js';
	import { resource, errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { track } from '#lib/analytics/track.js';
	import { fmt, fmtDate, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import type { Program, ProgramDay, ProgramExercise, WorkoutHistory, WorkoutSession } from '#lib/api/types.js';

	const program = resource(() => api.get<Program>('/workout/program'));
	const active = resource(() => api.get<WorkoutSession>('/workout/sessions/active'));
	const history = resource(() => api.get<WorkoutHistory>('/workout/history', { query: { days: 56 } }));

	$effect(() => {
		program.load();
		active.load();
		history.load();
	});

	let genOpen = $state(false);
	let exOpen = $state(false);
	let swapOpen = $state(false);
	let sel = $state<{ day: ProgramDay; pe: ProgramExercise } | null>(null);
	let starting = $state<string | null>(null);

	async function start(day: ProgramDay) {
		if (active.data) {
			goto('/train/session');
			return;
		}
		starting = day.id;
		try {
			await api.post<WorkoutSession>('/workout/sessions', { program_day_id: day.id });
			track('workout_started', { source: 'program' });
			await goto('/train/session');
		} catch (e) {
			toast.error(errorMessage(e, t('common.error')));
		} finally {
			starting = null;
		}
	}

	function openExercise(day: ProgramDay, pe: ProgramExercise) {
		sel = { day, pe };
		exOpen = true;
	}

	const weekdayName = (n: number) => fmtDate(new Date(2024, 0, n === 0 ? 7 : n), { weekday: 'long' });
	const weeks = $derived(
		(history.data?.weekly ?? []).map((w) => ({
			key: w.week_start,
			label: fmtDate(w.week_start, { day: 'numeric', month: 'numeric' }),
			title: t('train.week_of', { date: fmtDate(w.week_start, { day: 'numeric', month: 'short' }) }),
			value: w.volume_kg
		}))
	);
	const avgVolume = $derived(weeks.length ? weeks.reduce((a, w) => a + w.value, 0) / weeks.length : null);
	const thisWeek = $derived(history.data?.weekly.at(-1));
</script>

<Header profile title={t('nav.train')}>
	{#snippet actions()}
		<IconButton label={t('train.library')} href="/train/exercises"><Search size={20} /></IconButton>
		<IconButton label={t('train.history')} href="/train/history"><History size={20} /></IconButton>
	{/snippet}
</Header>

<div class="flex flex-col gap-4">
	{#if active.data}
		<a href="/train/session" class="flex min-h-16 items-center gap-3 rounded-[22px] bg-inverse px-4 py-3 text-inverse-text active:opacity-90">
			<span class="grid size-10 place-items-center rounded-full bg-inverse-text/10"><Timer size={20} /></span>
			<span class="min-w-0 flex-1">
				<span class="block text-[15px] font-semibold">{t('train.in_progress')}</span>
				<span class="block truncate text-[13px] opacity-70">{active.data.day?.name ?? t('train.free_session')}</span>
			</span>
			<ChevronRight size={20} />
		</a>
	{/if}

	{#if program.initial}
		<Skeleton class="h-28 w-full" rounded="rounded-[22px]" />
		<Skeleton class="h-56 w-full" rounded="rounded-[22px]" />
	{:else if program.notFound}
		<Card>
			<EmptyState icon={Dumbbell} title={t('train.no_program')} body={t('train.no_program_body')}>
				{#snippet action()}<Button onclick={() => (genOpen = true)}><AiSparkle size={16} />{t('train.generate')}</Button>{/snippet}
			</EmptyState>
		</Card>
	{:else if program.error && !program.data}
		<Card><ErrorState error={program.error} onretry={() => program.load()} /></Card>
	{:else if program.data}
		{@const p = program.data}
		<Card>
			<div class="flex items-start justify-between gap-3">
				<div class="min-w-0">
					<p class="text-[13px] font-medium text-muted">{tOr(`train.goal_${p.goal}`, p.goal)}</p>
					<h2 class="mt-0.5 text-xl leading-tight font-semibold tracking-tight">{p.name}</h2>
				</div>
				<IconButton size={36} label={t('train.regenerate')} onclick={() => (genOpen = true)}><RefreshCw size={16} /></IconButton>
			</div>
			<div class="mt-4 flex gap-6">
				<StatTile size="sm" label={t('train.per_week')} value={p.days_per_week} unit={t('unit.days')} />
				<StatTile size="sm" label={t('train.length')} value={p.weeks} unit={t('train.weeks')} />
			</div>
			{#if p.notes}<p class="mt-3 text-sm leading-relaxed text-muted">{p.notes}</p>{/if}
		</Card>

		{#each [...p.days].sort((a, b) => a.day_index - b.day_index) as day (day.id)}
			<Card padded={false}>
				<div class="flex items-center justify-between gap-3 px-4 pt-4 pb-2">
					<div class="min-w-0">
						<p class="text-xs font-medium text-muted">
							{t('train.day_n', { n: day.day_index + 1 })}{#if day.weekday !== null && day.weekday !== undefined}{' · '}{weekdayName(day.weekday)}{/if}
						</p>
						<h3 class="truncate text-[17px] font-semibold">{day.name}</h3>
					</div>
					<Button size="sm" loading={starting === day.id} onclick={() => start(day)}><Play size={15} />{t('train.start')}</Button>
				</div>
				<ul>
					{#each day.exercises as pe (pe.exercise.id)}
						<li class="border-t border-border first:border-t-0">
							<button type="button" class="flex min-h-14 w-full items-center gap-3 px-4 py-2.5 text-left active:bg-surface-2" onclick={() => openExercise(day, pe)}>
								<span class="min-w-0 flex-1">
									<span class="block truncate text-[15px] font-medium">{pe.exercise.name}</span>
									<span class="block truncate text-xs text-muted">{muscles(pe.exercise)}</span>
								</span>
								<span class="num shrink-0 text-right text-[13px]">
									<span class="block font-semibold">{pe.sets} × {repRange(pe.reps_min, pe.reps_max)}</span>
									<span class="block text-xs text-muted">RPE {pe.rpe} · {pe.rest_seconds}{t('unit.sec')}</span>
								</span>
							</button>
						</li>
					{/each}
				</ul>
			</Card>
		{/each}
	{/if}

	<section class="mt-2" aria-labelledby="vol-h">
		<div class="mb-2 flex items-center justify-between px-1">
			<h2 id="vol-h" class="text-xl font-semibold tracking-tight">{t('train.weekly_volume')}</h2>
			<a href="/train/history" class="min-h-11 content-center text-sm font-medium text-muted">{t('common.see_all')}</a>
		</div>
		<Card>
			{#if history.initial}
				<Skeleton class="h-40 w-full" />
			{:else if history.error && !history.data}
				<ErrorState error={history.error} onretry={() => history.load()} />
			{:else if weeks.length}
				<div class="mb-4 flex gap-6">
					<StatTile size="sm" label={t('train.this_week')} value={thisWeek?.volume_kg ?? 0} unit={t('unit.kg')} />
					<StatTile size="sm" label={t('train.sessions')} value={thisWeek?.sessions ?? 0} />
				</div>
				<BarChart bars={weeks} label={t('train.weekly_volume')} unit={t('unit.kg')} target={avgVolume} />
				<p class="mt-2 flex items-center gap-1.5 text-xs text-muted">
					<span class="h-0 w-3 border-t-[1.5px] border-dashed border-text opacity-70"></span>{t('train.avg_volume', { kg: fmt(avgVolume ?? 0) })}
				</p>
			{:else}
				<p class="py-6 text-center text-sm text-muted">{t('train.no_history')}</p>
			{/if}
		</Card>
	</section>
</div>

<GenerateProgramSheet bind:open={genOpen} ondone={() => program.load()} />
<ExerciseSheet
	bind:open={exOpen}
	exercise={sel?.pe.exercise ?? null}
	prescription={sel?.pe}
	onswap={() => {
		exOpen = false;
		swapOpen = true;
	}}
/>
<SwapSheet bind:open={swapOpen} exercise={sel?.pe.exercise ?? null} dayId={sel?.day.id} onswapped={(p) => program.set(p)} />
