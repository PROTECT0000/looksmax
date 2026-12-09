<script lang="ts">
	// Hairstyle try-on: the user's front photo edited to wear this style (POST /hair/styles/{id}/preview job).
	// Mount it inside {#key styleId} so a running job never lands on another style.
	import { RefreshCw, Sparkles } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import { api, ApiError } from '#lib/api/client.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import type { HairPreview, HairPreviews, JobRef } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { styleId, styleName, class: cls = '' }: { styleId: string; styleName: string; class?: string } = $props();

	let preview = $state<HairPreview | null>(null);
	let loaded = $state(false);
	let noPhoto = $state(false);
	let side = $state<'before' | 'after'>('after');
	const job = new JobRunner<{ preview: HairPreview }>();

	$effect(() => {
		api
			.get<HairPreviews>('/hair/previews', { query: { style_id: styleId } })
			.then((r) => (preview = r.previews[0] ?? null))
			.catch(() => {})
			.finally(() => (loaded = true));
	});

	async function generate() {
		noPhoto = false;
		const r = await job.run(() => api.post<JobRef>(`/hair/styles/${styleId}/preview`, {}));
		if (r?.preview) {
			preview = r.preview;
			side = 'after';
			job.reset();
			return;
		}
		const code = job.error instanceof ApiError ? job.error.code : '';
		if (code === 'no_face_photo') {
			noPhoto = true;
			job.reset();
		} else if (code === 'preview_quota') {
			toast.error(t('me.hair.preview_quota'));
			job.reset();
		}
	}

	const stages = $derived([
		{ key: 'editing', label: t('me.hair.preview_stage_editing') },
		{ key: 'saving', label: t('me.hair.preview_stage_saving') }
	]);
	const sides = $derived([
		{ value: 'before' as const, label: t('me.hair.before') },
		{ value: 'after' as const, label: t('me.hair.after') }
	]);
</script>

<div class={cls}>
	{#if !loaded}
		<Skeleton class="h-11 w-full" rounded="rounded-full" />
	{:else if job.status === 'running' || job.status === 'error'}
		<div class="rounded-[20px] bg-surface-2 p-4">
			<JobProgress job={job as JobRunner<unknown>} {stages} onretry={generate} />
		</div>
	{:else if preview}
		<div class="relative aspect-[4/5] overflow-hidden rounded-[20px] bg-surface-2">
			<img
				src={side === 'before' && preview.source_photo ? preview.source_photo.url : preview.photo.url}
				alt={t('me.hair.preview_alt', { name: styleName })}
				class="absolute inset-0 h-full w-full object-cover"
			/>
			<div class="absolute top-2 right-2">
				<IconButton label={t('common.regenerate')} size={36} onclick={generate}><RefreshCw size={16} /></IconButton>
			</div>
			{#if preview.source_photo}
				<div class="absolute bottom-2 left-1/2 w-44 -translate-x-1/2">
					<SegmentedControl size="sm" label={t('me.hair.try_on')} options={sides} bind:value={side} />
				</div>
			{/if}
		</div>
		{#if preview.provider === 'placeholder'}<p class="mt-2 px-1 text-xs text-muted">{t('me.hair.preview_sample')}</p>{/if}
	{:else if noPhoto}
		<div class="flex items-center gap-3">
			<p class="flex-1 text-sm text-muted">{t('me.hair.preview_no_photo')}</p>
			<Button size="sm" variant="secondary" href="/me/progress">{t('me.hair.preview_add_photo')}</Button>
		</div>
	{:else}
		<Button variant="secondary" block onclick={generate}><Sparkles size={17} />{t('me.hair.try_on')}</Button>
	{/if}
</div>
