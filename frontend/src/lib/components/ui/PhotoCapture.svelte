<script lang="ts">
	// Capture or pick a photo, downscale client-side (≤2560px JPEG, converts HEIC), upload to POST /photos.
	// With guide="face" an oval + eye line framing overlay is shown before and after capture.
	import { Camera, ImagePlus, RotateCcw } from '@lucide/svelte';
	import Button from './Button.svelte';
	import FaceGuide from './FaceGuide.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { uploadPhoto } from '#lib/media/image.js';
	import type { Photo, PhotoKind } from '#lib/api/types.js';

	let {
		kind,
		photo = $bindable(null),
		guide = 'none',
		facing = 'environment',
		label,
		hint,
		aspect = '3 / 4',
		onuploaded,
		controls = true,
		showLabel = true,
		busy = $bindable(false),
		class: cls = ''
	}: {
		kind: PhotoKind;
		photo?: Photo | null;
		guide?: 'none' | 'front' | 'side' | 'angle45';
		facing?: 'user' | 'environment';
		label?: string;
		hint?: string;
		aspect?: string;
		onuploaded?: (p: Photo) => void;
		/** Show the built-in take/retake buttons. Set false when the parent renders its own (use openCamera/openLibrary). */
		controls?: boolean;
		/** Show label + hint over the empty frame. */
		showLabel?: boolean;
		/** True while the picked photo is being processed or uploaded. */
		busy?: boolean;
		class?: string;
	} = $props();

	export function openCamera() {
		cameraInput?.click();
	}
	export function openLibrary() {
		libraryInput?.click();
	}
	export function retryUpload() {
		if (lastFile) handle(lastFile);
	}
	export function failed() {
		return status === 'error';
	}

	let cameraInput: HTMLInputElement | undefined = $state();
	let libraryInput: HTMLInputElement | undefined = $state();
	let preview = $state<string | null>(null);
	let status = $state<'idle' | 'processing' | 'uploading' | 'error'>('idle');
	let errorText = $state('');
	let lastFile = $state<File | null>(null);

	const shown = $derived(preview ?? photo?.url ?? null);
	$effect(() => {
		busy = status === 'processing' || status === 'uploading';
	});

	async function handle(file: File | undefined) {
		if (!file) return;
		lastFile = file;
		if (preview) URL.revokeObjectURL(preview);
		preview = URL.createObjectURL(file);
		status = 'processing';
		errorText = '';
		try {
			status = 'uploading';
			const p = await uploadPhoto(file, kind);
			photo = p;
			status = 'idle';
			onuploaded?.(p);
		} catch (e) {
			status = 'error';
			errorText = e instanceof Error && e.message === 'too_large' ? t('photo.too_large') : t('photo.failed');
		}
	}

	function onpick(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		handle(input.files?.[0]);
		input.value = '';
	}

	$effect(() => () => {
		if (preview) URL.revokeObjectURL(preview);
	});
</script>

<div class="flex flex-col gap-3 {cls}">
	<div class="relative w-full overflow-hidden rounded-[var(--radius-card)] bg-surface-2" style:aspect-ratio={aspect}>
		{#if shown}
			<img src={shown} alt={label ?? ''} class="absolute inset-0 h-full w-full object-cover" />
			{#if guide !== 'none'}<FaceGuide variant={guide} class="opacity-70" />{/if}
			{#if status === 'processing' || status === 'uploading'}
				<div class="absolute inset-0 grid place-items-center bg-black/45 text-white">
					<div class="flex flex-col items-center gap-2 text-sm font-medium">
						<span class="size-6 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
						{t(status === 'processing' ? 'photo.processing' : 'photo.uploading')}
					</div>
				</div>
			{/if}
		{:else}
			{#if guide !== 'none'}
				<FaceGuide variant={guide} />
				<div class="absolute inset-x-0 bottom-0 p-4 text-center text-white">
					<p class="text-[13px] font-medium">{t('photo.guide_eyes')}</p>
					<p class="mt-0.5 text-xs opacity-80">{t('photo.guide_hint')}</p>
				</div>
			{:else}
				<div class="absolute inset-0 grid place-items-center text-muted">
					<Camera size={36} strokeWidth={1.5} />
				</div>
			{/if}
			{#if label && showLabel}
				<div class="absolute inset-x-0 top-0 p-4 text-center">
					<p class="text-[15px] font-semibold {guide !== 'none' ? 'text-white' : ''}">{label}</p>
					{#if hint}<p class="mt-0.5 text-xs {guide !== 'none' ? 'text-white/80' : 'text-muted'}">{hint}</p>{/if}
				</div>
			{/if}
		{/if}
	</div>

	{#if status === 'error'}
		<p class="text-sm text-negative" role="alert">{errorText}</p>
	{/if}

	{#if controls}
	<div class="flex gap-2">
		{#if shown && status !== 'error'}
			<Button variant="secondary" block onclick={() => cameraInput?.click()} disabled={status !== 'idle'}>
				<RotateCcw size={18} />{t('photo.retake')}
			</Button>
		{:else}
			<Button block onclick={() => cameraInput?.click()}><Camera size={18} />{t('photo.take')}</Button>
			<Button variant="secondary" onclick={() => libraryInput?.click()} aria-label={t('photo.choose')}>
				<ImagePlus size={18} />
			</Button>
		{/if}
		{#if status === 'error' && lastFile}
			<Button variant="secondary" onclick={() => handle(lastFile ?? undefined)}>{t('common.retry')}</Button>
		{/if}
	</div>
	{/if}

	<input bind:this={cameraInput} type="file" accept="image/*" capture={facing} class="hidden" onchange={onpick} />
	<input bind:this={libraryInput} type="file" accept="image/*,.heic,.heif" class="hidden" onchange={onpick} />
</div>
