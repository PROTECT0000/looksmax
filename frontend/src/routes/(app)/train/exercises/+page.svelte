<script lang="ts">
	import { Search } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import ExerciseSheet from '#lib/components/train/ExerciseSheet.svelte';
	import SwapSheet from '#lib/components/train/SwapSheet.svelte';
	import { EQUIPMENT, MUSCLES, list } from '#lib/components/train/util.js';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';
	import type { Exercise } from '#lib/api/types.js';

	let q = $state('');
	let query = $state('');
	let equipment = $state('');
	let muscle = $state('');

	const results = resource(() =>
		api.get<Exercise[]>('/exercises', { query: { q: query || undefined, equipment: equipment || undefined, muscle: muscle || undefined } })
	);
	$effect(() => {
		void query;
		void equipment;
		void muscle;
		results.load();
	});
	const setQuery = debounce((v: string) => (query = v.trim()), 300);

	let picked = $state<Exercise | null>(null);
	let detailOpen = $state(false);
	let altOpen = $state(false);
</script>

<Header title={t('train.library')} back="/train" />

<div class="sticky top-0 z-10 -mx-4 bg-bg px-4 pt-1 pb-3">
	<div class="relative">
		<Search size={18} class="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-muted" />
		<input
			class="field pl-11"
			type="search"
			placeholder={t('train.library_placeholder')}
			aria-label={t('train.library')}
			bind:value={q}
			oninput={() => setQuery(q)}
		/>
	</div>
</div>

<div class="flex flex-col gap-3">
	<div class="no-scrollbar -mx-4 overflow-x-auto px-4">
		<div class="w-[640px]">
			<ChoiceChips
				size="sm"
				label={t('train.muscle')}
				options={[{ value: '', label: t('train.all_muscles') }, ...MUSCLES.map((m) => ({ value: m, label: t(`train.muscle_${m}`) }))]}
				bind:value={muscle}
			/>
		</div>
	</div>
	<div class="no-scrollbar -mx-4 overflow-x-auto px-4">
		<div class="w-[640px]">
			<ChoiceChips
				size="sm"
				label={t('train.equipment')}
				options={[{ value: '', label: t('train.any_equipment') }, ...EQUIPMENT.map((e) => ({ value: e, label: t(`train.eq_${e}`) }))]}
				bind:value={equipment}
			/>
		</div>
	</div>

	{#if results.initial}
		{#each [0, 1, 2, 3, 4] as i (i)}<Skeleton class="h-16 w-full" rounded="rounded-2xl" />{/each}
	{:else if results.error && !results.data}
		<Card><ErrorState error={results.error} onretry={() => results.load()} /></Card>
	{:else if results.data && results.data.length === 0}
		<Card><EmptyState icon={Search} title={t('train.library_empty')} body={t('train.library_empty_body')} /></Card>
	{:else if results.data}
		<ul class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface {results.loading ? 'opacity-60' : ''}">
			{#each results.data as ex (ex.id)}
				<li>
					<button
						type="button"
						class="flex min-h-16 w-full flex-col items-start justify-center px-4 py-3 text-left active:bg-surface-2"
						onclick={() => {
							picked = ex;
							detailOpen = true;
						}}
					>
						<span class="text-[15px] font-medium">{ex.name}</span>
						<span class="mt-0.5 text-[13px] text-muted">
							{list(ex.primary_muscles).map((m) => tOr(`train.muscle_${m}`, m)).join(', ')}
							{#if ex.level}· {tOr(`train.level_${ex.level}`, ex.level)}{/if}
						</span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>

<ExerciseSheet
	bind:open={detailOpen}
	exercise={picked}
	onswap={() => {
		detailOpen = false;
		altOpen = true;
	}}
/>
<SwapSheet bind:open={altOpen} exercise={picked} />
