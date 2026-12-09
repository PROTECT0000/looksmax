<script lang="ts">
	// Step 7: face photos as separate screens (shown as onboarding steps 7–9): rules → front → side → 45° (optional).
	// The footer drives the camera: "Take photo" first, then "Retake" + "Continue".
	import { onMount, untrack } from 'svelte';
	import StepFrame from './StepFrame.svelte';
	import PhotoRules from './PhotoRules.svelte';
	import { Camera, ImagePlus, RotateCcw } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import PhotoCapture from '#lib/components/ui/PhotoCapture.svelte';
	import { api } from '#lib/api/client.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Photo, PhotoKind } from '#lib/api/types.js';
	import { pick, saveError, saveStep, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	type Shot = 'front' | 'side' | 'angle45';
	const shots: { key: Shot; kind: PhotoKind; optional: boolean }[] = [
		{ key: 'front', kind: 'face_front', optional: false },
		{ key: 'side', kind: 'face_side', optional: false },
		{ key: 'angle45', kind: 'face_45', optional: true }
	];

	let photos = $state<Record<Shot, Photo | null>>({ front: null, side: null, angle45: null });
	let loading = $state(false);
	let error = $state('');
	let busy = $state(false);
	let capture: ReturnType<typeof PhotoCapture> | undefined = $state();

	// -1 = photo rules, 0..2 = shots. Resuming users (photos already saved) skip the rules.
	const resuming = untrack(() => !!pick(d, 'photos.front'));
	let phase = $state(resuming || sessionStorage.getItem('lm_photo_rules_seen') === '1' ? 0 : -1);
	const shot = $derived(shots[Math.max(0, phase)]);
	const photo = $derived(photos[shot.key]);

	onMount(async () => {
		await Promise.all(
			shots.map(async (s) => {
				const id = pick(d, `photos.${s.key}`);
				if (typeof id !== 'string' || !id) return;
				try {
					const p = await api.get<Photo>(`/photos/${id}`);
					if (!photos[s.key]) photos[s.key] = p;
				} catch {
					/* photo gone: the user retakes it */
				}
			})
		);
		// Resume at the first required shot that is still missing (or the optional one).
		if (phase >= 0) phase = photos.front ? (photos.side ? 2 : 1) : 0;
	});

	function startCapture() {
		sessionStorage.setItem('lm_photo_rules_seen', '1');
		phase = 0;
	}

	function back() {
		error = '';
		phase -= 1;
	}

	async function next() {
		error = '';
		if (phase < shots.length - 1) {
			phase += 1;
			window.scrollTo({ top: 0 });
			return;
		}
		loading = true;
		try {
			const p: Record<string, string> = { front: photos.front!.id, side: photos.side!.id };
			if (photos.angle45) p.angle45 = photos.angle45.id;
			onnext(await saveStep(7, { photos: p }));
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

{#if phase < 0}
	<StepFrame
		step={7}
		title={t('onboarding.s7.rules_title')}
		subtitle={t('onboarding.s7.rules_subtitle')}
		continueLabel={t('onboarding.s7.rules_ok')}
		onContinue={startCapture}
	>
		<PhotoRules />
	</StepFrame>
{:else}
	{#key shot.key}
		<StepFrame
			step={7}
			display={7 + phase}
			title={t(`onboarding.s7.${shot.key}_label`)}
			subtitle={t(`onboarding.s7.${shot.key}_hint`)}
			{error}
			onBack={phase > 0 || !resuming ? back : undefined}
		>
			<p class="-mt-3 text-[13px] font-medium text-muted">
				{t('onboarding.s7.shot_count', { n: phase + 1, total: shots.length })} · {shot.optional ? t('common.optional') : t('onboarding.s7.required')}
			</p>
			<PhotoCapture
				bind:this={capture}
				bind:busy
				bind:photo={photos[shot.key]}
				kind={shot.kind}
				guide={shot.key}
				facing="user"
				label={t(`onboarding.s7.${shot.key}_label`)}
				controls={false}
				showLabel={false}
			/>
			{#snippet footer()}
				{#if busy}
					<Button block size="lg" loading disabled>{t('photo.uploading')}</Button>
				{:else if photo}
					<div class="flex gap-2">
						<Button variant="secondary" size="lg" class="flex-1" onclick={() => capture?.openCamera()}>
							<RotateCcw size={18} />{t('photo.retake')}
						</Button>
						<Button size="lg" class="flex-1" {loading} onclick={next}>{t('common.continue')}</Button>
					</div>
				{:else}
					<div class="flex gap-2">
						<Button size="lg" class="flex-1" onclick={() => capture?.openCamera()}><Camera size={18} />{t('photo.take')}</Button>
						<Button variant="secondary" size="lg" onclick={() => capture?.openLibrary()} aria-label={t('photo.choose')}><ImagePlus size={18} /></Button>
					</div>
					{#if shot.optional}
						<button type="button" class="mt-1 min-h-11 w-full text-[14px] font-semibold text-muted active:opacity-60" disabled={loading} onclick={next}>
							{t('onboarding.s7.skip')}
						</button>
					{/if}
				{/if}
			{/snippet}
		</StepFrame>
	{/key}
{/if}
