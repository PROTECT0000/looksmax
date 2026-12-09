<script lang="ts">
	// Exercise details: muscles, equipment, cues, contraindications. Optional prescription and swap action.
	import { Repeat } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import { api } from '#lib/api/client.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import type { Exercise, ExerciseRef, ProgramExercise } from '#lib/api/types.js';
	import { list, repRange } from './util.js';

	let {
		open = $bindable(false),
		exercise,
		prescription,
		onswap
	}: {
		open?: boolean;
		exercise: Exercise | ExerciseRef | null;
		prescription?: ProgramExercise | null;
		onswap?: () => void;
	} = $props();

	let full = $state<Exercise | null>(null);
	let loading = $state(false);

	// Program rows only carry an ExerciseRef: look up the full record by name (best effort).
	$effect(() => {
		const ex = exercise;
		if (!open || !ex) return;
		if ('cues' in ex) {
			full = ex;
			return;
		}
		full = null;
		loading = true;
		api
			.get<Exercise[]>('/exercises', { query: { q: ex.name } })
			.then((rs) => (full = rs.find((r) => r.id === ex.id) ?? null))
			.catch(() => (full = null))
			.finally(() => (loading = false));
	});

	const muscleLabel = (m: string) => tOr(`train.muscle_${m}`, m);
</script>

<BottomSheet bind:open title={exercise?.name}>
	{#if exercise}
		<div class="flex flex-col gap-5 pt-1">
			{#if prescription}
				<div class="grid grid-cols-3 gap-2 rounded-2xl bg-surface-2 p-3 text-center">
					<div>
						<p class="num text-xl font-semibold">{prescription.sets} × {repRange(prescription.reps_min, prescription.reps_max)}</p>
						<p class="text-xs text-muted">{t('train.sets_reps')}</p>
					</div>
					<div>
						<p class="num text-xl font-semibold">{prescription.rpe}</p>
						<p class="text-xs text-muted">RPE</p>
					</div>
					<div>
						<p class="num text-xl font-semibold">{prescription.rest_seconds}<span class="text-xs text-muted">{t('unit.sec')}</span></p>
						<p class="text-xs text-muted">{t('train.rest')}</p>
					</div>
				</div>
				{#if prescription.notes}<p class="text-sm text-muted">{prescription.notes}</p>{/if}
			{/if}

			<div class="flex flex-wrap gap-1.5">
				{#each list(exercise.primary_muscles) as m (m)}<Badge tone="data">{muscleLabel(m)}</Badge>{/each}
				{#each list(full?.secondary_muscles) as m (m)}<Badge>{muscleLabel(m)}</Badge>{/each}
				{#each list(exercise.equipment) as e (e)}<Badge dot={false}>{tOr(`train.eq_${e}`, e)}</Badge>{/each}
			</div>

			{#if loading}
				<Skeleton class="h-24 w-full" />
			{:else if full}
				{#if full.description}<p class="text-[15px] leading-relaxed">{full.description}</p>{/if}
				{#if full.cues?.length}
					<section>
						<h3 class="mb-2 text-[13px] font-medium text-muted">{t('train.cues')}</h3>
						<ol class="flex flex-col gap-2">
							{#each full.cues as cue, i (i)}
								<li class="flex gap-3 text-[15px] leading-snug">
									<span class="num grid size-6 shrink-0 place-items-center rounded-full bg-surface-2 text-xs font-semibold">{i + 1}</span>{cue}
								</li>
							{/each}
						</ol>
					</section>
				{/if}
				{#if full.contraindications?.length}
					<section class="rounded-2xl bg-surface-2 p-3">
						<h3 class="mb-1 text-[13px] font-semibold">{t('train.careful_if')}</h3>
						<ul class="list-disc pl-5 text-sm text-muted">
							{#each full.contraindications as c, i (i)}<li>{c}</li>{/each}
						</ul>
					</section>
				{/if}
			{/if}

			{#if onswap}
				<Button variant="secondary" block onclick={onswap}><Repeat size={18} />{t('train.find_alternatives')}</Button>
			{/if}
		</div>
	{/if}
</BottomSheet>
