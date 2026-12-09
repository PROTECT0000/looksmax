<script lang="ts">
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import { CalendarDays, Lightbulb, RefreshCw } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import MacroLine from '#lib/components/nutrition/MacroLine.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';
	import type { JobRef, MealPlan } from '#lib/api/types.js';

	const plan = resource(() => api.get<MealPlan>('/nutrition/meal-plan'));
	const job = new JobRunner<unknown>();
	let dayIdx = $state(0);

	$effect(() => {
		plan.load().then((p) => {
			if (!p) return;
			const i = p.days.findIndex((d) => d.date === isoDate());
			dayIdx = i >= 0 ? i : 0;
		});
	});

	async function generate() {
		const r = await job.run(() => api.post<JobRef>('/nutrition/meal-plan'));
		if (job.status === 'done') {
			void r;
			toast.success(t('nutrition.plan_ready'));
			await plan.load();
			dayIdx = 0;
			job.reset();
		}
	}

	const stages = $derived([
		{ key: 'targets', label: t('nutrition.plan_stage_targets') },
		{ key: 'planning', label: t('nutrition.plan_stage_planning') },
		{ key: 'validating', label: t('nutrition.plan_stage_validating') }
	]);
	const day = $derived(plan.data?.days[dayIdx]);
	const dayKcal = $derived(day?.meals.reduce((a, m) => a + m.kcal, 0) ?? 0);
</script>

<Header title={t('nutrition.meal_plan')} back="/nutrition" subtitle={plan.data ? t('nutrition.week_of', { date: fmtDate(plan.data.week_start, { day: 'numeric', month: 'long' }) }) : undefined}>
	{#snippet actions()}
		{#if plan.data && job.status === 'idle'}
			<IconButton label={t('common.regenerate')} onclick={generate}><RefreshCw size={18} /></IconButton>
		{/if}
	{/snippet}
</Header>

{#if job.status === 'running' || job.status === 'error'}
	<Card class="p-5">
		<JobProgress {job} {stages} title={t('nutrition.plan_generating')} onretry={generate} />
	</Card>
{:else if plan.initial}
	<div class="flex flex-col gap-3">
		<Skeleton class="h-11 w-full" rounded="rounded-full" />
		{#each [0, 1, 2] as i (i)}<Skeleton class="h-32 w-full" rounded="rounded-[22px]" />{/each}
	</div>
{:else if plan.notFound}
	<Card>
		<EmptyState icon={CalendarDays} title={t('nutrition.plan_empty')} body={t('nutrition.plan_empty_body')}>
			{#snippet action()}<Button onclick={generate}><AiSparkle size={16} />{t('nutrition.plan_generate')}</Button>{/snippet}
		</EmptyState>
	</Card>
{:else if plan.error && !plan.data}
	<Card><ErrorState error={plan.error} onretry={() => plan.load()} /></Card>
{:else if plan.data}
	<div class="no-scrollbar -mx-4 mb-4 flex gap-1.5 overflow-x-auto px-4" role="tablist" aria-label={t('nutrition.meal_plan')}>
		{#each plan.data.days as d, i (d.date)}
			<button
				type="button"
				role="tab"
				aria-selected={i === dayIdx}
				class="flex h-14 min-w-12 shrink-0 flex-col items-center justify-center rounded-2xl px-2 transition-colors {i === dayIdx ? 'bg-inverse text-inverse-text' : 'bg-surface'}"
				onclick={() => (dayIdx = i)}
			>
				<span class="text-[11px] font-medium {i === dayIdx ? 'opacity-70' : 'text-muted'}">{fmtDate(d.date, { weekday: 'short' })}</span>
				<span class="num text-[15px] font-semibold">{fmtDate(d.date, { day: 'numeric' })}</span>
			</button>
		{/each}
	</div>

	{#if day}
		<p class="mb-3 px-1 text-[13px] text-muted">
			<span class="num font-semibold text-text">{fmt(dayKcal)}</span>
			{t('unit.kcal')} · {fmtDate(day.date, { weekday: 'long', day: 'numeric', month: 'long' })}
		</p>
		<div class="flex flex-col gap-3" role="tabpanel">
			{#each day.meals as m, i (i)}
				<Card>
					<div class="flex items-start justify-between gap-3">
						<div class="min-w-0">
							<p class="text-xs font-medium text-muted">{t(`meal.${m.meal}`)}</p>
							<h3 class="mt-0.5 text-[17px] leading-snug font-semibold">{m.name}</h3>
						</div>
						<p class="num shrink-0 text-right">
							<span class="block text-xl font-semibold">{fmt(m.kcal)}</span>
							<span class="block text-xs text-muted">{t('unit.kcal')}</span>
						</p>
					</div>
					{#if m.description}<p class="mt-2 text-sm leading-relaxed text-muted">{m.description}</p>{/if}
					{#if m.items.length}
						<ul class="mt-3 flex flex-col gap-1 border-t border-border pt-3">
							{#each m.items as it, j (j)}
								<li class="flex justify-between gap-3 text-sm">
									<span>{it.name}</span><span class="num text-muted">{fmt(it.grams)} g</span>
								</li>
							{/each}
						</ul>
					{/if}
					<MacroLine class="mt-3" m={{ kcal: m.kcal, protein_g: m.protein_g, carbs_g: m.carbs_g, fat_g: m.fat_g, fiber_g: 0 }} />
				</Card>
			{/each}
		</div>
	{/if}

	{#if plan.data.tips.length}
		<section class="mt-6">
			<h2 class="mb-2 px-1 text-[13px] font-medium text-muted">{t('nutrition.tips')}</h2>
			<Card>
				<ul class="flex flex-col gap-3">
					{#each plan.data.tips as tip, i (i)}
						<li class="flex gap-3 text-sm leading-relaxed">
							<Lightbulb size={16} class="mt-0.5 shrink-0 text-fat" aria-hidden="true" />{tip}
						</li>
					{/each}
				</ul>
			</Card>
		</section>
	{/if}
{/if}
