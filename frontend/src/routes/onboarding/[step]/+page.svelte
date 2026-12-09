<script lang="ts">
	// Onboarding wizard (8 steps). Guards the session, prefills from GET /onboarding, resumes at the next step.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import MobileShell from '#lib/components/ui/MobileShell.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import Step1 from '#lib/components/onboarding/Step1.svelte';
	import Step2 from '#lib/components/onboarding/Step2.svelte';
	import Step3 from '#lib/components/onboarding/Step3.svelte';
	import Step4 from '#lib/components/onboarding/Step4.svelte';
	import Step5 from '#lib/components/onboarding/Step5.svelte';
	import Step6 from '#lib/components/onboarding/Step6.svelte';
	import Step7 from '#lib/components/onboarding/Step7.svelte';
	import Step8 from '#lib/components/onboarding/Step8.svelte';
	import type { StepResponse } from '#lib/components/onboarding/util.js';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { session } from '#lib/api/session.svelte.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { OnboardingState } from '#lib/api/types.js';

	const steps = [Step1, Step2, Step3, Step4, Step5, Step6, Step7, Step8];
	const ob = resource(() => api.get<OnboardingState>('/onboarding'));
	let ready = $state(false);

	const step = $derived(Number.parseInt(page.params.step ?? '1', 10));

	$effect(() => {
		session.init().then(async () => {
			if (!session.user) return goto('/login');
			if (session.user.onboarding_completed_at) return goto('/today');
			await ob.load();
			ready = true;
		});
	});

	// Keep the step in range and never ahead of the next unsaved step.
	$effect(() => {
		if (!ready || !ob.data) return;
		const maxStep = Math.min(8, Math.max(1, (ob.data.step ?? 0) + 1));
		if (!Number.isFinite(step) || step < 1) goto('/onboarding/1', { replaceState: true });
		else if (step > maxStep) goto(`/onboarding/${maxStep}`, { replaceState: true });
	});

	function onnext(res: StepResponse) {
		const cur = ob.data;
		ob.set({
			step: Math.max(cur?.step ?? 0, res.step ?? step),
			completed_at: cur?.completed_at ?? null,
			data: { ...(cur?.data ?? {}), ...(res.data ?? {}) }
		});
		window.scrollTo({ top: 0 });
		goto(`/onboarding/${Math.min(8, step + 1)}`);
	}

	const Current = $derived(steps[Math.min(8, Math.max(1, step || 1)) - 1]);
</script>

<svelte:head><title>{t('onboarding.page_title')} · {t('app.name')}</title></svelte:head>

<MobileShell>
	{#if ob.error}
		<ErrorState error={ob.error} onretry={() => ob.load()} class="mt-24" />
	{:else if !ready || !ob.data}
		<div class="flex flex-col gap-4 pt-2">
			<Skeleton class="h-11 w-full" />
			<Skeleton class="mt-4 h-9 w-3/4" />
			<Skeleton class="h-5 w-full" />
			<Skeleton class="mt-4 h-40 w-full" rounded="rounded-[22px]" />
			<Skeleton class="h-28 w-full" rounded="rounded-[22px]" />
		</div>
	{:else}
		{#key step}
			<Current data={ob.data.data ?? {}} {onnext} />
		{/key}
	{/if}
</MobileShell>
