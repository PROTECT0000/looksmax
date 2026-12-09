<script lang="ts">
	// Active workout session (full screen, no tab bar): log sets with big steppers, rest timer, PRs, finish summary.
	import { goto } from '$app/navigation';
	import { fade } from 'svelte/transition';
	import { Check, Dumbbell, Lightbulb, Trash2, Trophy, X } from '@lucide/svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Stepper from '#lib/components/ui/Stepper.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import StatTile from '#lib/components/ui/StatTile.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import RestTimer from '#lib/components/train/RestTimer.svelte';
	import { clock, repRange } from '#lib/components/train/util.js';
	import { api } from '#lib/api/client.js';
	import { resource, errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { haptic } from '#lib/util/haptics.js';
	import type { FinishResult, LogSetResult, WorkoutSession } from '#lib/api/types.js';

	const res = resource(() => api.get<WorkoutSession>('/workout/sessions/active'));
	let sess = $state<WorkoutSession | null>(null);
	let cur = $state(0);
	let weight = $state(20);
	let reps = $state(8);
	let rpe = $state<number | null>(null);
	let logging = $state(false);
	let restEnds = $state<number | null>(null);
	let restTotal = $state(90);
	let pr = $state<{ name: string; metric: string; value: number } | null>(null);
	let finishOpen = $state(false);
	let finishing = $state(false);
	let notes = $state('');
	let summary = $state<FinishResult['summary'] | null>(null);
	let now = $state(Date.now());

	$effect(() => {
		res.load().then((s) => {
			if (!s) {
				if (res.notFound) goto('/train');
				return;
			}
			sess = s;
			const i = s.exercises.findIndex((e) => e.sets.filter((x) => !x.is_warmup).length < e.target.sets);
			select(i >= 0 ? i : 0);
		});
	});

	$effect(() => {
		const id = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(id);
	});

	const elapsed = $derived(sess ? (now - Date.parse(sess.started_at)) / 1000 : 0);
	const ex = $derived(sess?.exercises[cur]);
	const doneSets = $derived(sess ? sess.exercises.reduce((a, e) => a + e.sets.length, 0) : 0);
	const plannedSets = $derived(sess ? sess.exercises.reduce((a, e) => a + Math.max(e.target.sets, e.sets.length), 0) : 0);

	function select(i: number) {
		if (!sess?.exercises[i]) return;
		cur = i;
		const e = sess.exercises[i];
		const last = e.sets[e.sets.length - 1];
		weight = last?.weight_kg ?? e.suggestion?.weight_kg ?? 20;
		reps = last?.reps ?? e.suggestion?.reps ?? e.target.reps_min;
		rpe = null;
	}

	async function logSet() {
		if (!sess || !ex) return;
		logging = true;
		const setIndex = ex.sets.reduce((m, s) => Math.max(m, s.set_index), 0) + 1;
		try {
			const r = await api.post<LogSetResult>(`/workout/sessions/${sess.id}/sets`, {
				exercise_id: ex.exercise.id,
				set_index: setIndex,
				reps,
				weight_kg: weight,
				rpe: rpe ?? undefined
			});
			ex.sets.push(r.set);
			haptic(15);
			if (r.pr) {
				pr = { name: ex.exercise.name, metric: r.pr.metric, value: r.pr.value };
				haptic([30, 60, 30, 60, 80]);
				toast.show(t('train.pr_toast', { name: ex.exercise.name }), { kind: 'xp' });
				setTimeout(() => (pr = null), 2600);
			}
			restTotal = ex.target.rest_seconds || 90;
			restEnds = Date.now() + restTotal * 1000;
			if (ex.sets.length >= ex.target.sets) {
				const next = sess.exercises.findIndex((e, i) => i > cur && e.sets.length < e.target.sets);
				if (next >= 0) select(next);
			}
		} catch (e) {
			toast.error(errorMessage(e, t('train.log_failed')));
		} finally {
			logging = false;
		}
	}

	async function deleteSet(exIdx: number, setId: string) {
		if (!sess) return;
		try {
			await api.del(`/workout/sets/${setId}`);
			sess.exercises[exIdx].sets = sess.exercises[exIdx].sets.filter((s) => s.id !== setId);
		} catch (e) {
			toast.error(errorMessage(e, t('common.error')));
		}
	}

	async function finish() {
		if (!sess) return;
		finishing = true;
		try {
			const r = await api.post<FinishResult>(`/workout/sessions/${sess.id}/finish`, { notes: notes.trim() || undefined });
			summary = r.summary;
			finishOpen = false;
			restEnds = null;
			haptic([20, 40, 20]);
		} catch (e) {
			toast.error(errorMessage(e, t('common.error')));
		} finally {
			finishing = false;
		}
	}

	function prValue(metric: string, value: number) {
		return metric === 'reps' ? `${fmt(value)} ${t('unit.reps')}` : `${fmt(value, value % 1 ? 1 : 0)} ${t('unit.kg')}`;
	}
</script>

{#if summary}
	<div class="flex min-h-[80dvh] flex-col pt-6">
		<div class="animate-pop mx-auto grid size-16 place-items-center rounded-full bg-surface-2"><Check size={30} strokeWidth={2.5} /></div>
		<h1 class="mt-5 text-center text-[30px] font-semibold tracking-tight">{t('train.done_title')}</h1>
		<p class="mt-1 text-center text-sm text-muted">{sess?.day?.name ?? t('train.free_session')}</p>
		<Card class="mt-8 grid grid-cols-2 gap-x-4 gap-y-5">
			<StatTile label={t('train.duration')} value={summary.duration_min} unit={t('unit.min')} />
			<StatTile label={t('train.volume')} value={summary.volume_kg} unit={t('unit.kg')} />
			<StatTile label={t('train.sets')} value={summary.sets} />
			<StatTile label={t('train.est_burn')} value={summary.est_kcal} unit={t('unit.kcal')} />
		</Card>
		{#if summary.prs.length}
			<Card class="mt-3">
				<h2 class="mb-2 flex items-center gap-2 text-[15px] font-semibold"><Trophy size={18} class="text-fat" />{t('train.new_prs')}</h2>
				<ul class="flex flex-col gap-2">
					{#each summary.prs as p, i (i)}
						<li class="flex items-baseline justify-between gap-3 text-sm">
							<span>{p.exercise_name} <span class="text-muted">· {tOr(`train.metric_${p.metric}`, p.metric)}</span></span>
							<span class="num font-semibold">{prValue(p.metric, p.value)}</span>
						</li>
					{/each}
				</ul>
			</Card>
		{/if}
		<div class="mt-auto pt-8">
			<Button block size="lg" onclick={() => goto('/train')}>{t('common.done')}</Button>
		</div>
	</div>
{:else if res.initial}
	<div class="flex flex-col gap-4 pt-2">
		<Skeleton class="h-12 w-full" />
		<Skeleton class="h-80 w-full" rounded="rounded-[22px]" />
		<Skeleton class="h-20 w-full" rounded="rounded-[22px]" />
	</div>
{:else if res.error && !sess}
	<ErrorState error={res.error} onretry={() => res.load()} />
{:else if sess}
	<header class="sticky top-0 z-20 -mx-4 mb-4 bg-bg/90 px-4 pt-1 pb-3 backdrop-blur-xl">
		<div class="flex items-center gap-3">
			<IconButton label={t('train.minimize')} href="/train"><X size={20} /></IconButton>
			<div class="min-w-0 flex-1 text-center">
				<p class="truncate text-[13px] font-medium text-muted">{sess.day?.name ?? t('train.free_session')}</p>
				<p class="num text-xl leading-tight font-semibold" role="timer" aria-label={t('train.elapsed')}>{clock(elapsed)}</p>
			</div>
			<Button size="sm" onclick={() => (finishOpen = true)}>{t('train.finish')}</Button>
		</div>
		<ProgressBar class="mt-3" height={4} value={plannedSets ? doneSets / plannedSets : 0} label={t('train.progress_sets', { done: doneSets, total: plannedSets })} />
	</header>

	{#if sess.exercises.length === 0}
		<Card><EmptyState icon={Dumbbell} title={t('train.session_empty')} /></Card>
	{/if}

	<div class="flex flex-col gap-3 pb-28">
		{#each sess.exercises as e, i (e.exercise.id)}
			{@const done = e.sets.length >= e.target.sets}
			{#if i === cur}
				<Card class="ring-1 ring-border">
					<div class="flex items-start justify-between gap-3">
						<div class="min-w-0">
							<h2 class="text-xl leading-tight font-semibold tracking-tight">{e.exercise.name}</h2>
							<p class="num mt-1 text-[13px] text-muted">
								{t('train.target_line', { sets: e.target.sets, reps: repRange(e.target.reps_min, e.target.reps_max), rpe: e.target.rpe })}
							</p>
						</div>
						<span class="num shrink-0 rounded-full bg-surface-2 px-2.5 py-1 text-xs font-semibold">{e.sets.length}/{e.target.sets}</span>
					</div>

					{#if e.suggestion}
						<div class="mt-3 flex gap-2.5 rounded-2xl bg-surface-2 p-3">
							<Lightbulb size={16} class="mt-0.5 shrink-0 text-fat" aria-hidden="true" />
							<div class="text-[13px] leading-snug">
								<p class="num font-semibold">{t('train.suggestion', { weight: fmt(e.suggestion.weight_kg, 1), reps: e.suggestion.reps })}</p>
								{#if e.suggestion.note}<p class="mt-0.5 text-muted">{e.suggestion.note}</p>{/if}
							</div>
						</div>
					{/if}

					{#if e.sets.length}
						<ol class="mt-3 flex flex-col">
							{#each e.sets as s, si (s.id)}
								<li class="flex min-h-11 items-center gap-3 border-b border-border text-[15px] last:border-b-0">
									<span class="num grid size-7 place-items-center rounded-full bg-surface-2 text-xs font-semibold">{si + 1}</span>
									<span class="num flex-1 font-semibold">
										{fmt(s.weight_kg, s.weight_kg % 1 ? 1 : 0)}<span class="text-xs font-medium text-muted"> {t('unit.kg')}</span>
										<span class="mx-1 text-muted">×</span>{s.reps}
										{#if s.rpe}<span class="ml-2 text-xs font-medium text-muted">RPE {s.rpe}</span>{/if}
										{#if s.is_warmup}<span class="ml-2 text-xs font-medium text-muted">{t('train.warmup')}</span>{/if}
									</span>
									<button
										type="button"
										class="grid size-11 place-items-center rounded-full text-subtle active:text-negative"
										aria-label={t('train.delete_set', { n: si + 1 })}
										onclick={() => deleteSet(i, s.id)}
									>
										<Trash2 size={16} />
									</button>
								</li>
							{/each}
						</ol>
					{/if}

					<div class="mt-4 flex flex-col gap-4 border-t border-border pt-4">
						<div>
							<p class="mb-2 text-center text-xs font-medium text-muted">{t('train.weight')}</p>
							<Stepper label={t('train.weight')} bind:value={weight} step={2.5} min={0} max={500} digits={1} unit={t('unit.kg')} />
						</div>
						<div>
							<p class="mb-2 text-center text-xs font-medium text-muted">{t('train.reps')}</p>
							<Stepper label={t('train.reps')} bind:value={reps} step={1} min={0} max={100} unit={t('unit.reps')} />
						</div>
						<div>
							<p class="mb-2 text-xs font-medium text-muted">{t('train.rpe_label')}</p>
							<div class="flex gap-1.5" role="radiogroup" aria-label={t('train.rpe_label')}>
								{#each [6, 7, 8, 9, 10] as r (r)}
									<button
										type="button"
										role="radio"
										aria-checked={rpe === r}
										class="num min-h-11 flex-1 rounded-full text-[15px] font-semibold transition-colors {rpe === r ? 'bg-inverse text-inverse-text' : 'bg-surface-2'}"
										onclick={() => (rpe = rpe === r ? null : r)}
									>
										{r}
									</button>
								{/each}
							</div>
						</div>
						<Button block size="lg" loading={logging} onclick={logSet}>{t('train.log_set', { n: e.sets.length + 1 })}</Button>
					</div>
				</Card>
			{:else}
				<button type="button" class="flex min-h-16 w-full items-center gap-3 rounded-[var(--radius-card)] bg-surface px-4 py-3 text-left active:bg-surface-2" onclick={() => select(i)}>
					<span class="grid size-8 shrink-0 place-items-center rounded-full {done ? 'bg-inverse text-inverse-text' : 'bg-surface-2 text-muted'}">
						{#if done}<Check size={16} strokeWidth={3} />{:else}<span class="num text-xs font-semibold">{i + 1}</span>{/if}
					</span>
					<span class="min-w-0 flex-1">
						<span class="block truncate text-[15px] font-medium {done ? 'text-muted' : ''}">{e.exercise.name}</span>
						<span class="num block text-xs text-muted">{e.target.sets} × {repRange(e.target.reps_min, e.target.reps_max)}</span>
					</span>
					<span class="num shrink-0 text-xs font-semibold text-muted">{e.sets.length}/{e.target.sets}</span>
				</button>
			{/if}
		{/each}
	</div>

	<RestTimer bind:endsAt={restEnds} bind:total={restTotal} ondone={() => toast.show(t('train.rest_done'))} />

	{#if pr}
		<div class="pointer-events-none fixed inset-0 z-50 grid place-items-center" transition:fade={{ duration: 200 }} role="status">
			<div class="animate-pop flex flex-col items-center rounded-[28px] bg-surface-2 px-8 py-6 text-center shadow-2xl ring-1 ring-border">
				<span class="grid size-14 place-items-center rounded-full" style:background="color-mix(in oklab, var(--lm-fat) 22%, transparent)">
					<Trophy size={28} class="text-fat" />
				</span>
				<p class="mt-3 text-xl font-semibold">{t('train.new_pr')}</p>
				<p class="mt-0.5 text-sm text-muted">{pr.name}</p>
				<p class="num mt-2 text-[28px] font-semibold">{prValue(pr.metric, pr.value)}</p>
				<p class="text-xs text-muted">{tOr(`train.metric_${pr.metric}`, pr.metric)}</p>
			</div>
		</div>
	{/if}

	<BottomSheet bind:open={finishOpen} title={t('train.finish_title')} description={t('train.finish_body', { done: doneSets, total: plannedSets })}>
		<div class="flex flex-col gap-3 pt-1">
			<textarea class="field" rows="3" placeholder={t('train.notes_placeholder')} aria-label={t('train.notes_placeholder')} bind:value={notes}></textarea>
			<Button block loading={finishing} onclick={finish}>{t('train.finish')}</Button>
			<Button block variant="secondary" onclick={() => (finishOpen = false)}>{t('train.keep_going')}</Button>
		</div>
	</BottomSheet>
{/if}
