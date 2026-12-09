<script lang="ts">
	// Alternatives for an exercise (vector similarity). With a program day, each row can swap the exercise in.
	import { Repeat } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import { api } from '#lib/api/client.js';
	import { errorMessage } from '#lib/api/resource.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { fmt, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import type { Exercise, ExerciseRef, Program } from '#lib/api/types.js';
	import { EQUIPMENT, list } from './util.js';

	let {
		open = $bindable(false),
		exercise,
		dayId = null,
		onswapped
	}: { open?: boolean; exercise: ExerciseRef | null; dayId?: string | null; onswapped?: (p: Program) => void } = $props();

	let equipment = $state<string>('');
	let injury = $state('');
	let results = $state<(Exercise & { similarity?: number })[]>([]);
	let loading = $state(false);
	let error = $state<unknown>(null);
	let swapping = $state<string | null>(null);

	async function load() {
		if (!exercise) return;
		loading = true;
		error = null;
		try {
			results = await api.get<(Exercise & { similarity?: number })[]>(`/exercises/${exercise.id}/alternatives`, {
				query: { equipment: equipment || undefined, injury: injury.trim() || undefined }
			});
		} catch (e) {
			error = e;
		} finally {
			loading = false;
		}
	}

	$effect(() => {
		void equipment;
		if (open && exercise) load();
	});

	async function swap(to: Exercise) {
		if (!exercise || !dayId) return;
		swapping = to.id;
		try {
			const p = await api.post<Program>(`/workout/program/days/${dayId}/swap`, { from_exercise_id: exercise.id, to_exercise_id: to.id });
			toast.success(t('train.swapped', { from: exercise.name, to: to.name }));
			open = false;
			onswapped?.(p);
		} catch (e) {
			toast.error(errorMessage(e, t('common.error')));
		} finally {
			swapping = null;
		}
	}
</script>

<BottomSheet bind:open title={t('train.alternatives_title')} description={exercise?.name} fullHeight>
	<div class="flex flex-col gap-4 pt-1">
		<div>
			<ChoiceChips
				size="sm"
				label={t('train.equipment')}
				options={[{ value: '', label: t('train.any_equipment') }, ...EQUIPMENT.map((e) => ({ value: e, label: t(`train.eq_${e}`) }))]}
				bind:value={equipment}
			/>
		</div>
		<form
			class="flex gap-2"
			onsubmit={(e) => {
				e.preventDefault();
				load();
			}}
		>
			<input class="field h-11 flex-1" placeholder={t('train.injury_placeholder')} aria-label={t('train.injury_placeholder')} bind:value={injury} />
			<Button type="submit" size="sm" variant="secondary">{t('common.search')}</Button>
		</form>

		{#if loading && !results.length}
			{#each [0, 1, 2, 3] as i (i)}<Skeleton class="h-16 w-full" rounded="rounded-2xl" />{/each}
		{:else if error}
			<ErrorState {error} onretry={load} />
		{:else if !results.length}
			<EmptyState icon={Repeat} title={t('train.no_alternatives')} />
		{:else}
			<ul class="flex flex-col divide-y divide-border {loading ? 'opacity-60' : ''}">
				{#each results as ex (ex.id)}
					<li class="flex items-center gap-3 py-3">
						<div class="min-w-0 flex-1">
							<p class="text-[15px] font-medium">{ex.name}</p>
							<p class="mt-0.5 truncate text-[13px] text-muted">
								{list(ex.primary_muscles).map((m) => tOr(`train.muscle_${m}`, m)).join(', ')}
								{#if list(ex.equipment).length}· {list(ex.equipment).map((e) => tOr(`train.eq_${e}`, e)).join(', ')}{/if}
							</p>
						</div>
						{#if typeof ex.similarity === 'number'}
							<span class="num shrink-0 text-xs text-muted">{fmt(ex.similarity * 100)}%</span>
						{/if}
						{#if dayId}
							<Button size="sm" variant="secondary" loading={swapping === ex.id} onclick={() => swap(ex)}>{t('train.swap')}</Button>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</BottomSheet>
