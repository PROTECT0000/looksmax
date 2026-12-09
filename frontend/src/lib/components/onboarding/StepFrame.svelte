<script lang="ts">
	// Shared onboarding chrome: back + progress + counter on top, content, sticky Continue at the bottom.
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { ChevronLeft } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import ProgressBar from '#lib/components/ui/ProgressBar.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	// Backend onboarding has 8 steps; the face photo step (7) is shown as three screens, so users see 10.
	const TOTAL_STEPS = 10;

	let {
		step,
		title,
		subtitle,
		canContinue = true,
		loading = false,
		error = '',
		continueLabel,
		onContinue,
		hideFooter = false,
		children,
		footerExtra,
		footer,
		onBack,
		display
	}: {
		step: number;
		title: string;
		subtitle?: string;
		canContinue?: boolean;
		loading?: boolean;
		error?: string;
		continueLabel?: string;
		onContinue?: () => void;
		hideFooter?: boolean;
		children: Snippet;
		footerExtra?: Snippet;
		/** Overrides the back button (e.g. to go back between sub-steps); default goes to the previous step. */
		onBack?: () => void;
		/** Replaces the default Continue button inside the sticky footer. */
		footer?: Snippet;
		/** Step number shown in the progress (defaults to the backend step, shifted after the photo screens). */
		display?: number;
	} = $props();

	const shown = $derived(display ?? (step >= 8 ? step + 2 : step));
</script>

<div class="flex min-h-[calc(100dvh-max(env(safe-area-inset-top),16px)-max(env(safe-area-inset-bottom),16px))] flex-col">
	<div class="flex h-11 items-center gap-3">
		{#if step > 1 || onBack}
			<IconButton label={t('common.back')} variant="ghost" class="-ml-2" onclick={() => (onBack ? onBack() : goto(step === 8 ? '/onboarding/7?back=1' : `/onboarding/${step - 1}`))}>
				<ChevronLeft size={24} />
			</IconButton>
		{:else}
			<span class="w-1"></span>
		{/if}
		<ProgressBar value={shown / TOTAL_STEPS} height={4} label={t('onboarding.progress', { n: shown, total: TOTAL_STEPS })} class="flex-1" />
		<span class="num w-11 text-right text-[13px] font-medium text-muted">{shown}/{TOTAL_STEPS}</span>
	</div>

	<div class="mt-6 mb-6">
		<h1 class="text-[28px] leading-[1.15] font-semibold tracking-[-0.02em]">{title}</h1>
		{#if subtitle}<p class="mt-2 text-[15px] leading-relaxed text-muted">{subtitle}</p>{/if}
	</div>

	<div class="flex flex-1 flex-col gap-6">
		{@render children()}
	</div>

	{#if !hideFooter}
		<div class="sticky bottom-0 -mx-4 mt-8 bg-gradient-to-t from-bg from-70% to-transparent px-4 pt-6 pb-1">
			{#if error}<p class="mb-3 text-sm text-negative" role="alert">{error}</p>{/if}
			{#if footerExtra}{@render footerExtra()}{/if}
			{#if footer}
				{@render footer()}
			{:else}
				<Button block size="lg" disabled={!canContinue} {loading} onclick={onContinue}>{continueLabel ?? t('common.continue')}</Button>
			{/if}
		</div>
	{/if}
</div>
