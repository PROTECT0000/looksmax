<script lang="ts">
	// Today: streak/level strip + customizable insight cards (layout from GET /dashboard).
	import { Flame, ListChecks, SlidersHorizontal } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import StatTile from '#lib/components/ui/StatTile.svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import Ring from '#lib/components/charts/Ring.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import TrendChart from '#lib/components/charts/TrendChart.svelte';
	import HabitGrid from '#lib/components/charts/HabitGrid.svelte';
	import Sparkline from '#lib/components/charts/Sparkline.svelte';
	import { rollingBand } from '#lib/components/charts/util.js';
	import InsightCard from '#lib/components/today/InsightCard.svelte';
	import EmptyHint from '#lib/components/today/EmptyHint.svelte';
	import TaskList from '#lib/components/today/TaskList.svelte';
	import CustomizeSheet from '#lib/components/today/CustomizeSheet.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { fmt, fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';
	import { debounce, haptic } from '#lib/util/haptics.js';
	import type { Dashboard, InsightKey, Task, TaskCompleteResult, TodayTasks } from '#lib/api/types.js';

	const date = isoDate();
	const tasks = resource(() => api.get<TodayTasks>('/tasks/today', { query: { date } }));
	const dash = resource(() => api.get<Dashboard>('/dashboard'));

	$effect(() => {
		tasks.load();
		dash.load();
	});

	const ins = $derived(dash.data?.insights ?? {});
	const layout = $derived<InsightKey[]>(dash.data?.layout ?? ['tasks', 'calories', 'macros', 'weight_trend', 'workouts_week', 'habit_grid', 'looks_score']);
	let customizeOpen = $state(false);

	// --- Tasks: optimistic toggle with rollback ---
	const pending = new Set<string>();
	async function toggle(task: Task & { completed: boolean }) {
		const d = tasks.data;
		if (!d || pending.has(task.id)) return;
		const target = d.tasks.find((x) => x.id === task.id);
		if (!target) return;
		pending.add(task.id);
		const wasDone = target.completed;
		const prevLevel = d.level;
		target.completed = !wasDone;
		haptic(wasDone ? 8 : [12, 40, 18]);
		try {
			const r = wasDone
				? await api.del<TaskCompleteResult>(`/tasks/${task.id}/complete`, { query: { date } })
				: await api.post<TaskCompleteResult>(`/tasks/${task.id}/complete`, { date });
			if (r) {
				d.xp = r.xp;
				d.streak = r.streak;
				if (r.level !== d.level) d.level = r.level;
			}
			if (!wasDone) {
				toast.show(t('xp.gain', { xp: task.xp }), { kind: 'xp' });
				if (r && r.level > prevLevel) toast.success(t('today.level_up', { level: r.level }));
				// Level progress is server-computed: refresh quietly.
				refreshProgress();
			} else refreshProgress();
		} catch {
			target.completed = wasDone;
			toast.error(t('today.tasks.toggle_failed'));
		} finally {
			pending.delete(task.id);
		}
	}
	const refreshProgress = debounce(async () => {
		try {
			const fresh = await api.get<TodayTasks>('/tasks/today', { query: { date } });
			if (tasks.data && !pending.size) {
				tasks.data.level_progress = fresh.level_progress;
				tasks.data.xp = fresh.xp;
				tasks.data.level = fresh.level;
				tasks.data.streak = fresh.streak;
			}
		} catch {
			/* keep optimistic values */
		}
	}, 900);

	// --- Layout: optimistic, debounced PUT ---
	let savedLayout: InsightKey[] | null = null;
	const persistLayout = debounce(async (next: InsightKey[]) => {
		try {
			await api.put('/dashboard/layout', { layout: next });
			savedLayout = null;
		} catch {
			if (savedLayout && dash.data) dash.data.layout = savedLayout;
			savedLayout = null;
			toast.error(t('today.customize.failed'));
		}
	}, 600);
	function changeLayout(next: InsightKey[]) {
		if (!dash.data) return;
		savedLayout ??= [...dash.data.layout];
		dash.data.layout = next;
		persistLayout(next);
	}

	// --- Derived insight data ---
	const weightPoints = $derived(
		rollingBand((ins.weight_trend?.points ?? []).map((p) => ({ date: p.date, value: p.weight_kg, trend: p.trend_kg })))
	);
	const latestWeight = $derived.by(() => {
		const pts = ins.weight_trend?.points ?? [];
		for (let i = pts.length - 1; i >= 0; i--) {
			const v = pts[i].trend_kg ?? pts[i].weight_kg;
			if (typeof v === 'number') return v;
		}
		return null;
	});
	const looks = $derived(ins.looks_score);
	const looksValues = $derived((looks?.points ?? []).map((p) => p.overall));
	const loading = $derived(tasks.initial || dash.initial);
	const failed = $derived(!tasks.data && !dash.data && (tasks.error || dash.error));
</script>

<svelte:head><title>{t('nav.today')} · {t('app.name')}</title></svelte:head>

<Header profile title={t('nav.today')}>
	{#snippet eyebrow()}{fmtDate(date, { weekday: 'long', day: 'numeric', month: 'long' })}{/snippet}
	{#snippet actions()}
		<IconButton label={t('today.customize.title')} onclick={() => (customizeOpen = true)} disabled={!dash.data}>
			<SlidersHorizontal size={19} />
		</IconButton>
	{/snippet}
</Header>

{#if loading}
	<div class="flex flex-col gap-3" aria-busy="true">
		<Skeleton class="h-[76px] w-full" rounded="rounded-[22px]" />
		<Skeleton class="h-72 w-full" rounded="rounded-[22px]" />
		<Skeleton class="h-44 w-full" rounded="rounded-[22px]" />
	</div>
{:else if failed}
	<ErrorState
		error={tasks.error ?? dash.error}
		onretry={() => {
			tasks.load();
			dash.load();
		}}
	/>
{:else}
	<div class="flex flex-col gap-3">
		{#if tasks.data}
			{@const td = tasks.data}
			<div class="flex items-stretch gap-3 rounded-[var(--radius-card)] bg-surface p-4">
				<div class="flex items-center gap-3 pr-4">
					<span class="grid size-11 place-items-center rounded-full bg-surface-2">
						<Flame size={20} class={td.streak > 0 ? 'text-energy' : 'text-subtle'} fill={td.streak > 0 ? 'currentColor' : 'none'} />
					</span>
					<div class="leading-none">
						<p class="num text-2xl font-semibold tracking-tight">{fmt(td.streak)}</p>
						<p class="mt-1 text-xs font-medium text-muted">{t('today.streak_label')}</p>
					</div>
				</div>
				<div class="w-px bg-border" aria-hidden="true"></div>
				<div class="flex min-w-0 flex-1 flex-col justify-center gap-2 pl-1">
					<div class="flex items-baseline justify-between gap-2">
						<span class="text-[15px] font-semibold">{t('level.label', { level: td.level })}</span>
						<span class="num text-xs font-medium text-muted">{fmt(td.xp)} {t('unit.xp')}</span>
					</div>
					<ProgressBar value={td.level_progress} height={6} label={t('today.level_progress')} />
				</div>
			</div>
		{/if}

		{#each layout as key (key)}
			{#if key === 'tasks'}
				<InsightCard title={t('today.insight.tasks')}>
					{#if tasks.error && !tasks.data}
						<ErrorState error={tasks.error} onretry={() => tasks.load()} class="py-4" />
					{:else if tasks.data && tasks.data.tasks.length}
						<TaskList tasks={tasks.data.tasks} ontoggle={toggle} />
					{:else}
						<EmptyState icon={ListChecks} title={t('today.tasks.empty_title')} body={t('today.tasks.empty_body')} class="py-4" />
					{/if}
				</InsightCard>
			{:else if key === 'calories'}
				<InsightCard title={t('today.insight.calories')} href="/nutrition">
					{#if ins.calories && ins.calories.target > 0}
						{@const c = ins.calories}
						<div class="flex items-center gap-5">
							<Ring value={c.consumed} max={c.target} size={116} stroke={10} label={t('today.insight.calories')}>
								{#snippet center()}
									<div class="flex flex-col items-center leading-none">
										<span class="num text-[26px] font-semibold tracking-tight">{fmt(Math.abs(c.remaining))}</span>
										<span class="mt-1 text-[11px] font-medium text-muted">{c.remaining >= 0 ? t('chart.left') : t('chart.over')}</span>
									</div>
								{/snippet}
							</Ring>
							<div class="flex flex-1 flex-col gap-4">
								<StatTile label={t('today.calories.eaten')} value={c.consumed} unit={t('unit.kcal')} size="sm" />
								<StatTile label={t('today.calories.target')} value={c.target} unit={t('unit.kcal')} size="sm" />
							</div>
						</div>
					{:else}
						<EmptyHint text={t('today.calories.empty')} href="/nutrition" action={t('today.calories.log')} />
					{/if}
				</InsightCard>
			{:else if key === 'macros'}
				<InsightCard title={t('today.insight.macros')} href="/nutrition">
					{#if ins.macros}
						{@const m = ins.macros}
						<MacroBar
							variant="targets"
							protein={m.protein.consumed}
							fat={m.fat.consumed}
							carbs={m.carbs.consumed}
							targets={{ protein: m.protein.target, fat: m.fat.target, carbs: m.carbs.target }}
						/>
					{:else}
						<EmptyHint text={t('today.macros.empty')} href="/nutrition" action={t('today.calories.log')} />
					{/if}
				</InsightCard>
			{:else if key === 'weight_trend'}
				<InsightCard title={t('today.insight.weight_trend')} href="/me/progress">
					{#if weightPoints.filter((p) => p.value != null || p.trend != null).length >= 2}
						<div class="mb-2 flex items-end justify-between">
							<StatTile
								label={t('today.weight.trend')}
								value={latestWeight}
								digits={1}
								unit={t('unit.kg')}
								delta={ins.weight_trend?.change_7d ?? null}
								deltaUnit=" {t('unit.kg')}"
								deltaLabel={t('today.weight.vs_week')}
								goodDirection="none"
							/>
						</div>
						<TrendChart points={weightPoints} label={t('today.insight.weight_trend')} unit={t('unit.kg')} digits={1} height={150} trendLabel={t('today.weight.trend')} valueLabel={t('today.weight.scale')} />
					{:else}
						<EmptyHint text={t('today.weight.empty')} href="/me/progress" action={t('today.weight.log')} />
					{/if}
				</InsightCard>
			{:else if key === 'workouts_week'}
				<InsightCard title={t('today.insight.workouts_week')} href="/train">
					{#if ins.workouts_week}
						{@const w = ins.workouts_week}
						<div class="flex items-end gap-6">
							<div class="flex flex-col">
								<span class="text-[13px] font-medium text-muted">{t('today.workouts.sessions')}</span>
								<span class="num mt-1 flex items-baseline gap-1 text-[32px] leading-none font-semibold tracking-tight">
									{w.done}<span class="text-lg font-medium text-muted">/{w.planned}</span>
								</span>
							</div>
							<StatTile label={t('today.workouts.volume')} value={w.volume_kg} unit={t('unit.kg')} size="sm" />
						</div>
						<div class="mt-4 flex gap-1.5" role="img" aria-label={t('today.workouts.summary', { done: w.done, planned: w.planned })}>
							{#each Array.from({ length: Math.max(w.planned, w.done) }, (_, i) => i) as i (i)}
								<span class="h-2 flex-1 rounded-full {i < w.done ? 'bg-data' : 'bg-surface-3'}"></span>
							{/each}
						</div>
					{:else}
						<EmptyHint text={t('today.workouts.empty')} href="/train" action={t('today.workouts.start')} />
					{/if}
				</InsightCard>
			{:else if key === 'habit_grid'}
				<InsightCard title={t('today.insight.habit_grid')}>
					{#if ins.habit_grid?.days?.length}
						<HabitGrid days={ins.habit_grid.days} label={t('today.insight.habit_grid')} />
					{:else}
						<EmptyHint text={t('today.habits.empty')} />
					{/if}
				</InsightCard>
			{:else if key === 'looks_score'}
				<InsightCard title={t('today.insight.looks_score')} href="/me">
					{#if looks && looks.latest != null}
						<div class="flex items-end justify-between gap-4">
							<div class="flex gap-6">
								<StatTile label={t('today.looks.latest')} value={looks.latest} digits={1} unit={t('unit.per_10')} />
								{#if looks.potential != null}
									<StatTile label={t('today.looks.potential')} value={looks.potential} digits={1} unit={t('unit.per_10')} />
								{/if}
							</div>
							{#if looksValues.length >= 2}
								<Sparkline values={looksValues} width={96} height={40} label={t('today.insight.looks_score')} />
							{/if}
						</div>
					{:else}
						<EmptyHint text={t('today.looks.empty')} href="/me" action={t('today.looks.open')} />
					{/if}
				</InsightCard>
			{/if}
		{/each}

		<button
			type="button"
			class="mt-1 flex min-h-12 items-center justify-center gap-2 rounded-full text-[14px] font-medium text-muted active:text-text disabled:opacity-40"
			onclick={() => (customizeOpen = true)}
			disabled={!dash.data}
		>
			<SlidersHorizontal size={16} />{t('today.customize.title')}
		</button>
	</div>
{/if}

<CustomizeSheet bind:open={customizeOpen} {layout} onchange={changeLayout} />
