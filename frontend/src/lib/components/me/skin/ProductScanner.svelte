<script lang="ts">
	// Photo of a product label → POST /skincare/products/scan (job) → overlay of ingredient lines + fit + conflicts.
	import { ScanLine } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import PhotoCapture from '#lib/components/ui/PhotoCapture.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { overlayColor } from '#lib/components/vision/colors.js';
	import ConflictList from './ConflictList.svelte';
	import { api } from '#lib/api/client.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import type { Photo, Product, ProductScan } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { open = $bindable(false), onfinddupes }: { open?: boolean; onfinddupes?: (p: Product) => void } = $props();

	const job = new JobRunner<ProductScan>();
	let photo = $state<Photo | null>(null);
	let selectedId = $state<string | null>(null);
	const scan = $derived(job.status === 'done' ? (job.result ?? null) : null);
	const lines = $derived(scan?.annotations ?? []);

	async function start(p: Photo) {
		photo = p;
		await job.run(() => api.post('/skincare/products/scan', { photo_id: p.id }));
	}
	function reset() {
		job.reset();
		photo = null;
		selectedId = null;
	}
	const stages = $derived([
		{ key: 'reading', label: t('me.skin.scan_stage_read') },
		{ key: 'matching', label: t('me.skin.scan_stage_match') },
		{ key: 'checking', label: t('me.skin.scan_stage_check') }
	]);
	const p = (a: { payload?: unknown; label: string }) => (a.payload ?? {}) as { ingredient?: string; note?: string };
</script>

<BottomSheet bind:open title={t('me.skin.scan_title')} description={scan ? undefined : t('me.skin.scan_sub')} fullHeight dismissible={job.status !== 'running'} onclose={reset}>
	{#if job.status === 'idle'}
		<PhotoCapture kind="product" aspect="4 / 5" label={t('me.skin.scan_label')} hint={t('me.skin.scan_hint')} onuploaded={start} />
	{:else if job.status === 'running' || job.status === 'error'}
		{#if photo}<img src={photo.url} alt="" class="mb-5 h-40 w-full rounded-[20px] object-cover opacity-70" />{/if}
		<JobProgress job={job as JobRunner<unknown>} {stages} onretry={() => photo && start(photo)} />
	{:else if scan}
		<div class="flex flex-col gap-5">
			<div class="flex items-center gap-4">
				<Ring value={scan.fit.score} max={10} digits={0} size={84} stroke={7} color="var(--lm-trend)" label={t('me.skin.fit')} unit={t('unit.per_10')} />
				<div class="min-w-0">
					<p class="text-xs text-muted">{scan.product.brand}</p>
					<p class="text-[17px] leading-snug font-semibold">{scan.product.name}</p>
					<p class="mt-1 text-[13px] leading-relaxed text-muted">{scan.fit.summary}</p>
				</div>
			</div>

			{#if scan.photo?.url}
				<VisionOverlay
					src={scan.photo.url}
					width={scan.photo.analysis_width}
					height={scan.photo.analysis_height}
					annotations={lines}
					alt={t('me.skin.scan_alt')}
					showLabels={false}
					bind:selectedId
				>
					{#snippet popover(a)}
						<div class="flex items-center gap-2">
							<span class="size-2 rounded-full" style:background={overlayColor(a.category)}></span>
							<p class="text-[15px] font-semibold">{p(a).ingredient ?? a.label}</p>
						</div>
						<p class="mt-0.5 text-xs text-muted">{t(`me.skin.ing.${a.category === 'conflict' || a.category === 'watch' ? a.category : 'ok'}`)}</p>
						{#if p(a).note}<p class="mt-1.5 text-[13px] leading-relaxed">{p(a).note}</p>{/if}
					{/snippet}
				</VisionOverlay>
				<p class="-mt-3 text-xs text-subtle">{t('me.skin.scan_best_effort')}</p>
			{/if}

			{#if lines.length}
				<ul class="flex flex-wrap gap-1.5" aria-label={t('vision.list')}>
					{#each lines as a (a.id)}
						<li>
							<button
								type="button"
								class="inline-flex min-h-9 items-center gap-1.5 rounded-full px-3 text-[13px] font-medium {selectedId === a.id ? 'bg-surface-3' : 'bg-surface-2'}"
								aria-pressed={selectedId === a.id}
								onclick={() => (selectedId = selectedId === a.id ? null : a.id)}
							>
								<span class="size-2 rounded-full" style:background={overlayColor(a.category)}></span>
								{p(a).ingredient ?? a.label}
							</button>
						</li>
					{/each}
				</ul>
			{/if}

			{#if scan.fit.good?.length || scan.fit.watch?.length}
				<div class="grid grid-cols-2 gap-3">
					<div class="rounded-[20px] bg-surface-2 p-4">
						<p class="text-[13px] font-semibold">{t('me.skin.good_for_you')}</p>
						<ul class="mt-2 flex flex-col gap-1 text-[13px] text-muted">{#each scan.fit.good as g, i (i)}<li>{g}</li>{/each}</ul>
					</div>
					<div class="rounded-[20px] bg-surface-2 p-4">
						<p class="text-[13px] font-semibold">{t('me.skin.watch_out')}</p>
						<ul class="mt-2 flex flex-col gap-1 text-[13px] text-muted">{#each scan.fit.watch as w, i (i)}<li>{w}</li>{/each}</ul>
					</div>
				</div>
			{/if}

			<section>
				<h3 class="mb-2 px-1 text-[13px] font-medium text-muted">{t('me.skin.with_routine')}</h3>
				<ConflictList conflicts={scan.conflicts ?? []} />
			</section>

			<div class="flex gap-2">
				<Button variant="secondary" class="flex-1" onclick={reset}><ScanLine size={17} />{t('me.skin.scan_another')}</Button>
				{#if scan.product?.id}
					<Button class="flex-1" onclick={() => onfinddupes?.(scan.product)}>{t('me.skin.find_dupes')}</Button>
				{/if}
			</div>
		</div>
	{/if}
</BottomSheet>
