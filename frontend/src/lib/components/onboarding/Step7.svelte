<script lang="ts">
	// Step 7: three guided face photos (front + side required, 45° optional).
	import { onMount, untrack } from 'svelte';
	import { Check, Info } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import StepFrame from './StepFrame.svelte';
	import PhotoRules from './PhotoRules.svelte';
	import PhotoCapture from '#lib/components/ui/PhotoCapture.svelte';
	import { api } from '#lib/api/client.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Photo, PhotoKind } from '#lib/api/types.js';
	import { pick, saveError, saveStep, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	type Shot = 'front' | 'side' | 'angle45';
	const shots: { key: Shot; kind: PhotoKind; guide: 'front' | 'side' | 'angle45'; optional: boolean }[] = [
		{ key: 'front', kind: 'face_front', guide: 'front', optional: false },
		{ key: 'side', kind: 'face_side', guide: 'side', optional: false },
		{ key: 'angle45', kind: 'face_45', guide: 'angle45', optional: true }
	];

	let photos = $state<Record<Shot, Photo | null>>({ front: null, side: null, angle45: null });
	let current = $state<Shot>('front');
	let loading = $state(false);
	let rulesOpen = $state(false);
	// Show the photo rules first; skip them when photos already exist (resuming) or were already acknowledged.
	let briefed = $state(untrack(() => !!pick(d, 'photos.front')) || sessionStorage.getItem('lm_photo_rules_seen') === '1');
	function startCapture() {
		sessionStorage.setItem('lm_photo_rules_seen', '1');
		briefed = true;
	}
	let error = $state('');

	onMount(() => {
		for (const s of shots) {
			const id = pick(d, `photos.${s.key}`);
			if (typeof id === 'string' && id) {
				api
					.get<Photo>(`/photos/${id}`)
					.then((p) => {
						if (!photos[s.key]) photos[s.key] = p;
					})
					.catch(() => {});
			}
		}
	});

	function uploaded(s: Shot) {
		const next = shots.find((x) => !photos[x.key] && x.key !== s && !x.optional);
		if (next) current = next.key;
	}

	const valid = $derived(!!photos.front && !!photos.side);
	const shot = $derived(shots.find((s) => s.key === current)!);

	async function submit() {
		loading = true;
		error = '';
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

{#if !briefed}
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
	<StepFrame step={7} title={t('onboarding.s7.title')} subtitle={t('onboarding.s7.subtitle')} canContinue={valid} {loading} {error} onContinue={submit}>
	<div class="grid grid-cols-3 gap-2" role="tablist" aria-label={t('onboarding.s7.title')}>
		{#each shots as s (s.key)}
			{@const p = photos[s.key]}
			<button
				type="button"
				role="tab"
				aria-selected={current === s.key}
				class="relative flex min-h-16 flex-col items-start justify-end overflow-hidden rounded-2xl p-2.5 text-left transition-colors {current === s.key
					? 'bg-surface-3 ring-2 ring-text'
					: 'bg-surface-2'}"
				onclick={() => (current = s.key)}
			>
				{#if p}
					<img src={p.url} alt="" class="absolute inset-0 h-full w-full object-cover opacity-45" />
					<span class="absolute top-2 right-2 grid size-5 place-items-center rounded-full bg-inverse text-inverse-text"><Check size={12} strokeWidth={3} /></span>
				{/if}
				<span class="relative text-[13px] font-semibold">{t(`onboarding.s7.${s.key}`)}</span>
				<span class="relative text-[11px] text-muted">{s.optional ? t('common.optional') : t('onboarding.s7.required')}</span>
			</button>
		{/each}
	</div>

	{#key current}
		<PhotoCapture
			kind={shot.kind}
			guide={shot.guide}
			facing="user"
			label={t(`onboarding.s7.${shot.key}_label`)}
			hint={t(`onboarding.s7.${shot.key}_hint`)}
			bind:photo={photos[current]}
			onuploaded={() => uploaded(current)}
		/>
	{/key}


		<button type="button" class="mx-auto flex min-h-11 items-center gap-1.5 text-[13px] font-semibold text-muted active:opacity-60" onclick={() => (rulesOpen = true)}>
			<Info size={15} />{t('onboarding.s7.rules_view')}
		</button>
	</StepFrame>
	<BottomSheet bind:open={rulesOpen} title={t('onboarding.s7.rules_title')}>
		<PhotoRules />
	</BottomSheet>
{/if}
