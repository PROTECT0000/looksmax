<script lang="ts">
	// Before/after photo compare with a draggable divider. Optional thirds lines (normalized to each photo's
	// analysis image) are mapped through each photo's object-cover transform so they stay aligned.
	import { ChevronsLeftRight } from '@lucide/svelte';
	import type { Annotation, Photo } from '#lib/api/types.js';
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';

	let {
		before,
		after,
		beforeLines = [],
		afterLines = []
	}: { before: Photo; after: Photo; beforeLines?: Annotation[]; afterLines?: Annotation[] } = $props();

	let pos = $state(50);
	let box: HTMLDivElement | undefined = $state();
	let dragging = false;

	const frame = $derived(before.analysis_width / Math.max(1, before.analysis_height));

	/** Maps normalized image coords to normalized frame coords under object-fit: cover. */
	function mapper(p: Photo) {
		const ri = p.analysis_width / Math.max(1, p.analysis_height);
		if (ri > frame) {
			const w = ri / frame;
			const off = (1 - w) / 2;
			return (x: number, y: number) => [off + x * w, y] as const;
		}
		const h = frame / ri;
		const off = (1 - h) / 2;
		return (x: number, y: number) => [x, off + y * h] as const;
	}
	function lines(p: Photo, anns: Annotation[]) {
		const m = mapper(p);
		return anns
			.filter((a) => a.kind === 'line' && a.coords.length >= 4)
			.map((a) => {
				const [x1, y1] = m(a.coords[0], a.coords[1]);
				const [x2, y2] = m(a.coords[2], a.coords[3]);
				return { id: a.id, x1: x1 * 100, y1: y1 * 100, x2: x2 * 100, y2: y2 * 100 };
			});
	}
	const bl = $derived(lines(before, beforeLines));
	const al = $derived(lines(after, afterLines));

	function setFrom(e: PointerEvent) {
		if (!box) return;
		const r = box.getBoundingClientRect();
		pos = Math.min(100, Math.max(0, ((e.clientX - r.left) / r.width) * 100));
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowLeft') pos = Math.max(0, pos - 5);
		else if (e.key === 'ArrowRight') pos = Math.min(100, pos + 5);
		else return;
		e.preventDefault();
	}
</script>

{#snippet overlay(ls: { id: string; x1: number; y1: number; x2: number; y2: number }[])}
	{#if ls.length}
		<svg viewBox="0 0 100 100" preserveAspectRatio="none" class="pointer-events-none absolute inset-0 h-full w-full" aria-hidden="true">
			{#each ls as l (l.id)}
				<line x1={l.x1} y1={l.y1} x2={l.x2} y2={l.y2} stroke="black" stroke-opacity="0.35" stroke-width="3.5" vector-effect="non-scaling-stroke" />
				<line x1={l.x1} y1={l.y1} x2={l.x2} y2={l.y2} stroke="var(--lm-trend)" stroke-width="1.75" stroke-dasharray="7 5" vector-effect="non-scaling-stroke" />
			{/each}
		</svg>
	{/if}
{/snippet}

<div
	bind:this={box}
	class="relative w-full touch-pan-y overflow-hidden rounded-[var(--radius-card)] bg-surface-2 select-none"
	style:aspect-ratio="{before.analysis_width} / {before.analysis_height}"
	role="presentation"
	onpointerdown={(e) => {
		dragging = true;
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		setFrom(e);
	}}
	onpointermove={(e) => dragging && setFrom(e)}
	onpointerup={() => (dragging = false)}
	onpointercancel={() => (dragging = false)}
>
	<div class="absolute inset-0">
		<img src={after.url} alt={t('me.progress.after')} class="h-full w-full object-cover" draggable="false" />
		{@render overlay(al)}
	</div>
	<div class="absolute inset-0" style:clip-path="inset(0 {100 - pos}% 0 0)">
		<img src={before.url} alt={t('me.progress.before')} class="h-full w-full object-cover" draggable="false" />
		{@render overlay(bl)}
	</div>
	<span class="absolute top-3 left-3 rounded-full bg-black/65 px-2.5 py-1 text-xs font-medium text-white">
		{t('me.progress.before')}{#if before.taken_at}{' · '}{fmtDate(before.taken_at)}{/if}
	</span>
	<span class="absolute top-3 right-3 rounded-full bg-black/65 px-2.5 py-1 text-xs font-medium text-white">
		{t('me.progress.after')}{#if after.taken_at}{' · '}{fmtDate(after.taken_at)}{/if}
	</span>
	<div class="absolute inset-y-0 w-0.5 -translate-x-1/2 bg-white shadow-[0_0_8px_rgba(0,0,0,0.5)]" style:left="{pos}%"></div>
	<div
		class="absolute top-1/2 grid size-11 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full bg-white text-black shadow-lg"
		style:left="{pos}%"
		role="slider"
		tabindex="0"
		aria-label={t('me.progress.compare_slider')}
		aria-valuemin={0}
		aria-valuemax={100}
		aria-valuenow={Math.round(pos)}
		{onkeydown}
	>
		<ChevronsLeftRight size={20} />
	</div>
</div>
