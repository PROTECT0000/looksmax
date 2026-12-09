<script lang="ts">
	// Step 8: build the baseline (background job with staged progress) → baseline report → Today.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { Camera } from '@lucide/svelte';
	import StepFrame from './StepFrame.svelte';
	import BaselineReport from './BaselineReport.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import { api } from '#lib/api/client.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import { session } from '#lib/api/session.svelte.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Analysis, BaselineResult, JobRef } from '#lib/api/types.js';
	import type { OnNext } from './util.js';

	// Same props as the other steps (unused here: completion is a separate endpoint).
	let _props: { data?: Record<string, unknown>; onnext?: OnNext } = $props();

	const job = new JobRunner<BaselineResult & { reason?: string; status?: string }>();
	const stageKeys = ['analyzing_face', 'computing_targets', 'building_plan', 'hair', 'skincare', 'workout', 'done'];
	const stages = $derived(stageKeys.map((k) => ({ key: k, label: t(`onboarding.stage.${k}`) })));

	let analysis = $state<Analysis | null>(null);
	let analysisError = $state<unknown>(null);
	let rejected = $state<string | null>(null);
	let leaving = $state(false);

	async function start() {
		analysis = null;
		analysisError = null;
		rejected = null;
		const r = await job.run(() => api.post<JobRef>('/onboarding/complete'));
		if (!r) return;
		if (r.status === 'rejected' || r.reason) {
			rejected = r.reason ?? '';
			return;
		}
		await loadAnalysis(r.analysis_id);
	}

	async function loadAnalysis(id: string) {
		analysisError = null;
		try {
			const a = await api.get<Analysis>(`/analyses/${id}`);
			if (a.status === 'rejected') rejected = a.result?.photo_quality?.issues?.join(' ') ?? '';
			else analysis = a;
		} catch (e) {
			analysisError = e;
		}
	}

	async function leave(to: string) {
		leaving = true;
		try {
			await session.reloadUser();
		} catch {
			/* the app layout re-checks the session anyway */
		}
		await goto(to);
	}

	onMount(() => {
		start();
	});
</script>

{#if analysis}
	<StepFrame step={8} title={t('onboarding.s8.report_title')} subtitle={t('onboarding.s8.report_subtitle')} continueLabel={t('onboarding.s8.go_today')} loading={leaving} onContinue={() => leave('/today')}>
		<BaselineReport {analysis} />
		{#snippet footerExtra()}
			<Button variant="secondary" block class="mb-2" onclick={() => leave(`/me/analysis/${analysis!.id}`)} disabled={leaving}>{t('onboarding.s8.full_report')}</Button>
		{/snippet}
	</StepFrame>
{:else if rejected !== null}
	<StepFrame step={8} title={t('onboarding.s8.rejected_title')} subtitle={t('onboarding.s8.rejected_subtitle')} continueLabel={t('onboarding.s8.retake')} onContinue={() => goto('/onboarding/7')}>
		<div class="flex flex-col items-center rounded-[var(--radius-card)] bg-surface px-6 py-10 text-center">
			<div class="grid size-14 place-items-center rounded-full bg-surface-2 text-muted"><Camera size={24} /></div>
			{#if rejected}<p class="mt-4 max-w-[34ch] text-[15px] leading-relaxed">{rejected}</p>{/if}
			<ul class="mt-4 flex flex-col gap-1 text-[13px] text-muted">
				<li>{t('photo.guide_hint')}</li>
				<li>{t('photo.guide_hint2')}</li>
			</ul>
		</div>
	</StepFrame>
{:else}
	<StepFrame step={8} title={t('onboarding.s8.title')} subtitle={t('onboarding.s8.subtitle')} hideFooter>
		{#if job.status === 'done'}
			{#if analysisError}
				<ErrorState error={analysisError} onretry={() => job.result && loadAnalysis(job.result.analysis_id)} />
			{:else}
				<div class="flex flex-col gap-3">
					<Skeleton class="h-36 w-full" rounded="rounded-[22px]" />
					<Skeleton class="h-64 w-full" rounded="rounded-[22px]" />
				</div>
			{/if}
		{:else}
			<JobProgress {job} {stages} onretry={start} />
			{#if job.status === 'error'}
				<Button variant="ghost" block onclick={() => goto('/onboarding/7')}>{t('onboarding.s8.retake')}</Button>
			{:else}
				<p class="text-[13px] leading-relaxed text-muted">{t('onboarding.s8.keep_open')}</p>
			{/if}
		{/if}
	</StepFrame>
{/if}
