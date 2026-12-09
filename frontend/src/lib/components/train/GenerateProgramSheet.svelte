<script lang="ts">
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	// Generate (or regenerate) a training program: goal, days per week, equipment → background job.
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import { api } from '#lib/api/client.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Equipment, JobRef } from '#lib/api/types.js';
	import { EQUIPMENT, GOALS } from './util.js';

	let { open = $bindable(false), ondone }: { open?: boolean; ondone?: () => void } = $props();

	let goal = $state<string>('aesthetic');
	let days = $state(3);
	let equipment = $state<Equipment[]>(['dumbbells']);
	const job = new JobRunner<unknown>();

	const stages = $derived([
		{ key: 'selecting', label: t('train.gen_stage_selecting') },
		{ key: 'building', label: t('train.gen_stage_building') },
		{ key: 'validating', label: t('train.gen_stage_validating') }
	]);

	async function generate() {
		await job.run(() =>
			api.post<JobRef>('/workout/program/generate', { goal, days_per_week: days, equipment: equipment.length ? equipment : ['none'] })
		);
		if (job.status === 'done') {
			toast.success(t('train.program_ready'));
			open = false;
			job.reset();
			ondone?.();
		}
	}
</script>

{#snippet submit()}
	<Button block onclick={generate}><AiSparkle size={16} />{t('train.generate')}</Button>
{/snippet}

<BottomSheet
	bind:open
	title={t('train.generate_title')}
	description={job.status === 'idle' ? t('train.generate_sub') : undefined}
	dismissible={job.status !== 'running'}
	footer={job.status === 'idle' ? submit : undefined}
>
	{#if job.status === 'idle'}
		<div class="flex flex-col gap-5 pt-1">
			<div>
				<p class="mb-2 text-[13px] font-medium text-muted">{t('train.goal')}</p>
				<ChoiceChips label={t('train.goal')} options={GOALS.map((g) => ({ value: g, label: t(`train.goal_${g}`) }))} bind:value={goal} />
			</div>
			<div>
				<p class="mb-2 text-[13px] font-medium text-muted">{t('train.days_per_week')}</p>
				<ChoiceChips label={t('train.days_per_week')} options={[2, 3, 4, 5, 6].map((n) => ({ value: n, label: String(n) }))} bind:value={days} />
			</div>
			<div>
				<p class="mb-2 text-[13px] font-medium text-muted">{t('train.equipment')}</p>
				<ChoiceChips
					multiple
					size="sm"
					label={t('train.equipment')}
					options={EQUIPMENT.map((e) => ({ value: e, label: t(`train.eq_${e}`) }))}
					bind:values={equipment}
				/>
			</div>
		</div>
	{:else}
		<div class="py-2">
			<JobProgress {job} {stages} onretry={generate} />
		</div>
	{/if}
</BottomSheet>
