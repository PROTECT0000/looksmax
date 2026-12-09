<script lang="ts">
	// Interactive overlay on an analysis image. Coordinates are normalized 0..1 against the analysis image;
	// the frame uses the analysis_width/height aspect ratio so shapes align exactly at any rendered size.
	// - hover (mouse) or tap shows a popover anchored to the shape (custom content via the `popover` snippet)
	// - `selectedId` is bindable for two-way highlighting with a list
	// - `editable`: drag a selected box to move it, drag its corner handles to resize (emits onChange on release)
	// - `drawMode`: drag on the photo to draw a new box (emits onBoxDrawn)
	// - keyboard: Tab through shapes, Enter/Space selects, Esc clears, arrows move (Shift+arrows resize) when editable
	import type { Snippet } from 'svelte';
	import type { Annotation, Box } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { bbox, overlayColor } from './colors.js';

	let {
		src,
		width,
		height,
		annotations,
		alt,
		colors,
		selectedId = $bindable(null),
		hoverId = $bindable(null),
		editable = false,
		drawMode = $bindable(false),
		onBoxDrawn,
		onChange,
		popover,
		showPopover = true,
		showLabels = true,
		labelFor,
		rounded = 'rounded-[var(--radius-card)]',
		class: cls = ''
	}: {
		src: string;
		width: number;
		height: number;
		annotations: Annotation[];
		alt: string;
		colors?: Record<string, string>;
		selectedId?: string | null;
		hoverId?: string | null;
		editable?: boolean;
		drawMode?: boolean;
		onBoxDrawn?: (box: Box) => void;
		onChange?: (id: string, coords: number[]) => void;
		popover?: Snippet<[Annotation]>;
		showPopover?: boolean;
		showLabels?: boolean;
		labelFor?: (a: Annotation) => string;
		rounded?: string;
		class?: string;
	} = $props();

	let cw = $state(0);
	const ch = $derived(width > 0 ? (cw * height) / width : 0);
	const ratio = $derived(width > 0 && height > 0 ? `${width} / ${height}` : '4 / 3');

	// Live coordinates while dragging; cleared when new annotations arrive from the parent.
	let drafts = $state<Record<string, number[]>>({});
	$effect(() => {
		void annotations;
		drafts = {};
	});
	const coordsOf = (a: Annotation) => drafts[a.id] ?? a.coords;

	type Gesture =
		| { type: 'move'; id: string; start: [number, number]; orig: number[]; moved: boolean; pointer: number }
		| { type: 'resize'; id: string; corner: number; orig: number[]; pointer: number }
		| { type: 'draw'; start: [number, number]; cur: [number, number]; pointer: number };
	let gesture = $state<Gesture | null>(null);
	let svgEl: SVGSVGElement | undefined = $state();
	let hoverTimer: ReturnType<typeof setTimeout> | null = null;

	const MIN = 0.03;
	const clamp = (v: number) => Math.min(1, Math.max(0, v));
	const px = (v: number) => v * cw;
	const py = (v: number) => v * ch;

	function norm(e: PointerEvent): [number, number] {
		const r = svgEl!.getBoundingClientRect();
		return [clamp((e.clientX - r.left) / r.width), clamp((e.clientY - r.top) / r.height)];
	}

	const active = $derived(hoverId ?? selectedId);
	const activeAnn = $derived(annotations.find((a) => a.id === active) ?? null);
	const dimming = $derived(active !== null);

	function select(id: string) {
		selectedId = selectedId === id ? null : id;
	}

	function enter(e: PointerEvent, id: string) {
		if (e.pointerType !== 'mouse' || gesture) return;
		if (hoverTimer) clearTimeout(hoverTimer);
		hoverId = id;
	}
	function leave(e: PointerEvent) {
		if (e.pointerType !== 'mouse') return;
		if (hoverTimer) clearTimeout(hoverTimer);
		hoverTimer = setTimeout(() => (hoverId = null), 160);
	}
	function keepHover() {
		if (hoverTimer) clearTimeout(hoverTimer);
	}

	function shapeDown(e: PointerEvent, a: Annotation) {
		if (drawMode) return;
		e.stopPropagation();
		if (editable && a.kind === 'box') {
			selectedId = a.id;
			svgEl?.setPointerCapture(e.pointerId);
			gesture = { type: 'move', id: a.id, start: norm(e), orig: [...coordsOf(a)], moved: false, pointer: e.pointerId };
		} else {
			select(a.id);
		}
	}

	function handleDown(e: PointerEvent, a: Annotation, corner: number) {
		e.stopPropagation();
		svgEl?.setPointerCapture(e.pointerId);
		gesture = { type: 'resize', id: a.id, corner, orig: [...coordsOf(a)], pointer: e.pointerId };
	}

	function bgDown(e: PointerEvent) {
		if (drawMode) {
			const p = norm(e);
			svgEl?.setPointerCapture(e.pointerId);
			gesture = { type: 'draw', start: p, cur: p, pointer: e.pointerId };
		} else {
			selectedId = null;
			hoverId = null;
		}
	}

	function onmove(e: PointerEvent) {
		const g = gesture;
		if (!g || e.pointerId !== g.pointer) return;
		const p = norm(e);
		if (g.type === 'draw') {
			gesture = { ...g, cur: p };
		} else if (g.type === 'move') {
			let dx = p[0] - g.start[0];
			let dy = p[1] - g.start[1];
			if (!g.moved && Math.hypot(dx * cw, dy * ch) < 5) return;
			const [x1, y1, x2, y2] = g.orig;
			dx = Math.min(1 - x2, Math.max(-x1, dx));
			dy = Math.min(1 - y2, Math.max(-y1, dy));
			gesture = { ...g, moved: true };
			drafts = { ...drafts, [g.id]: [x1 + dx, y1 + dy, x2 + dx, y2 + dy] };
		} else {
			let [x1, y1, x2, y2] = g.orig;
			if (g.corner === 0 || g.corner === 3) x1 = Math.min(p[0], x2 - MIN);
			else x2 = Math.max(p[0], x1 + MIN);
			if (g.corner === 0 || g.corner === 1) y1 = Math.min(p[1], y2 - MIN);
			else y2 = Math.max(p[1], y1 + MIN);
			drafts = { ...drafts, [g.id]: [x1, y1, x2, y2] };
		}
	}

	function onup(e: PointerEvent) {
		const g = gesture;
		if (!g || e.pointerId !== g.pointer) return;
		gesture = null;
		if (g.type === 'draw') {
			const box: Box = [
				Math.min(g.start[0], g.cur[0]),
				Math.min(g.start[1], g.cur[1]),
				Math.max(g.start[0], g.cur[0]),
				Math.max(g.start[1], g.cur[1])
			];
			if (box[2] - box[0] >= MIN && box[3] - box[1] >= MIN) {
				drawMode = false;
				onBoxDrawn?.(box);
			}
		} else if (g.type === 'move' && !g.moved) {
			// a tap on an already-selected box keeps it selected (so handles stay visible)
		} else if (drafts[g.id]) {
			onChange?.(g.id, drafts[g.id]);
		}
	}

	function shapeKey(e: KeyboardEvent, a: Annotation) {
		if (e.key === 'Enter' || e.key === ' ') {
			e.preventDefault();
			select(a.id);
		} else if (e.key === 'Escape') {
			selectedId = null;
		} else if (editable && a.kind === 'box' && selectedId === a.id && e.key.startsWith('Arrow')) {
			e.preventDefault();
			const step = 0.01;
			const dx = e.key === 'ArrowLeft' ? -step : e.key === 'ArrowRight' ? step : 0;
			const dy = e.key === 'ArrowUp' ? -step : e.key === 'ArrowDown' ? step : 0;
			let [x1, y1, x2, y2] = coordsOf(a);
			if (e.shiftKey) {
				x2 = clamp(Math.max(x1 + MIN, x2 + dx));
				y2 = clamp(Math.max(y1 + MIN, y2 + dy));
			} else {
				const mx = Math.min(1 - x2, Math.max(-x1, dx));
				const my = Math.min(1 - y2, Math.max(-y1, dy));
				[x1, y1, x2, y2] = [x1 + mx, y1 + my, x2 + mx, y2 + my];
			}
			drafts = { ...drafts, [a.id]: [x1, y1, x2, y2] };
			onChange?.(a.id, [x1, y1, x2, y2]);
		}
	}

	function pairs(c: number[]) {
		const out: string[] = [];
		for (let i = 0; i + 1 < c.length; i += 2) out.push(`${px(c[i])},${py(c[i + 1])}`);
		return out.join(' ');
	}

	// Popover anchor (px) for the active shape.
	const anchor = $derived.by(() => {
		if (!activeAnn || cw === 0) return null;
		const [x1, y1, x2, y2] = bbox(coordsOf(activeAnn));
		const w = Math.min(272, cw - 16);
		const cx = px((x1 + x2) / 2);
		const left = Math.min(Math.max(8, cx - w / 2), cw - w - 8);
		const below = py((y1 + y2) / 2) < ch / 2;
		return { left, width: w, below, top: py(y2) + 10, bottom: ch - py(y1) + 10 };
	});

	function defaultTitle(a: Annotation) {
		const p = (a.payload ?? {}) as Record<string, unknown>;
		return String(p.title ?? p.ingredient ?? a.label ?? '');
	}
	function defaultDetail(a: Annotation) {
		const p = (a.payload ?? {}) as Record<string, unknown>;
		return p.detail ?? p.note ? String(p.detail ?? p.note) : '';
	}

	const drawRect = $derived(
		gesture?.type === 'draw'
			? {
					x: px(Math.min(gesture.start[0], gesture.cur[0])),
					y: py(Math.min(gesture.start[1], gesture.cur[1])),
					w: px(Math.abs(gesture.cur[0] - gesture.start[0])),
					h: py(Math.abs(gesture.cur[1] - gesture.start[1]))
				}
			: null
	);
	const corners = [
		[0, 1],
		[2, 1],
		[2, 3],
		[0, 3]
	] as const;
</script>

<div class="relative w-full {cls}">
	<div class="relative w-full overflow-hidden bg-surface-2 {rounded}" style:aspect-ratio={ratio} bind:clientWidth={cw}>
		<img {src} {alt} class="absolute inset-0 h-full w-full object-fill select-none" draggable="false" />
		{#if cw > 0}
			<svg
				bind:this={svgEl}
				width={cw}
				height={ch}
				class="absolute inset-0 {editable || drawMode ? 'touch-none' : 'touch-manipulation'} {drawMode ? 'cursor-crosshair' : ''}"
				role="group"
				aria-label={t('vision.overlay', { count: annotations.length })}
				onpointermove={onmove}
				onpointerup={onup}
				onpointercancel={onup}
			>
				<rect width={cw} height={ch} fill="transparent" role="presentation" onpointerdown={bgDown} />
				{#each annotations as a (a.id)}
					{@const c = coordsOf(a)}
					{@const color = overlayColor(a.category, colors)}
					{@const on = active === a.id}
					<g
						role="button"
						tabindex="0"
						aria-label={a.label}
						aria-pressed={selectedId === a.id}
						class="cursor-pointer outline-none transition-opacity duration-150 focus-visible:[&>.focus-ring]:opacity-100"
						opacity={dimming && !on ? 0.45 : 1}
						onpointerdown={(e) => shapeDown(e, a)}
						onpointerenter={(e) => enter(e, a.id)}
						onpointerleave={leave}
						onkeydown={(e) => shapeKey(e, a)}
						onfocus={() => (hoverId = null)}
					>
						{#if a.kind === 'box' && c.length >= 4}
							<rect
								class="focus-ring opacity-0"
								x={px(c[0]) - 4}
								y={py(c[1]) - 4}
								width={px(c[2] - c[0]) + 8}
								height={py(c[3] - c[1]) + 8}
								rx="10"
								fill="none"
								stroke="var(--lm-text)"
								stroke-width="2"
							/>
							<rect
								x={px(c[0])}
								y={py(c[1])}
								width={px(c[2] - c[0])}
								height={py(c[3] - c[1])}
								rx="8"
								fill={color}
								fill-opacity={on ? 0.2 : 0.06}
								stroke="black"
								stroke-opacity="0.35"
								stroke-width="4"
							/>
							<rect
								x={px(c[0])}
								y={py(c[1])}
								width={px(c[2] - c[0])}
								height={py(c[3] - c[1])}
								rx="8"
								fill="none"
								stroke={color}
								stroke-width={on ? 2.5 : 2}
								stroke-dasharray={a.category === 'estimated' ? '6 4' : undefined}
							/>
						{:else if a.kind === 'point' && c.length >= 2}
							<circle cx={px(c[0])} cy={py(c[1])} r="18" fill="transparent" />
							<circle class="focus-ring opacity-0" cx={px(c[0])} cy={py(c[1])} r="10" fill="none" stroke="var(--lm-text)" stroke-width="2" />
							<circle cx={px(c[0])} cy={py(c[1])} r={on ? 6 : 4.5} fill={color} stroke="black" stroke-opacity="0.45" stroke-width="2" />
						{:else if a.kind === 'line' && c.length >= 4}
							<polyline points={pairs(c)} fill="none" stroke="transparent" stroke-width="18" />
							<polyline points={pairs(c)} fill="none" stroke="black" stroke-opacity="0.35" stroke-width="3.5" stroke-linecap="round" />
							<polyline
								points={pairs(c)}
								fill="none"
								stroke={color}
								stroke-width={on ? 2.5 : 1.75}
								stroke-dasharray={a.category === 'thirds' || a.category === 'fifths' ? '7 5' : undefined}
								stroke-linecap="round"
							/>
						{:else if a.kind === 'polygon' && c.length >= 6}
							<polygon points={pairs(c)} fill={color} fill-opacity={on ? 0.24 : 0.1} stroke={color} stroke-width={on ? 2.5 : 1.75} stroke-linejoin="round" />
						{/if}
					</g>
				{/each}

				{#if editable && selectedId}
					{@const sel = annotations.find((a) => a.id === selectedId)}
					{#if sel && sel.kind === 'box'}
						{@const c = coordsOf(sel)}
						{#each corners as [ix, iy], i (i)}
							<g
								role="button"
								tabindex="-1"
								aria-label={t('vision.resize')}
								class="cursor-nwse-resize"
								onpointerdown={(e) => handleDown(e, sel, i)}
							>
								<circle cx={px(c[ix])} cy={py(c[iy])} r="22" fill="transparent" />
								<rect
									x={px(c[ix]) - 7}
									y={py(c[iy]) - 7}
									width="14"
									height="14"
									rx="4"
									fill="white"
									stroke={overlayColor(sel.category, colors)}
									stroke-width="2.5"
								/>
							</g>
						{/each}
					{/if}
				{/if}

				{#if drawRect}
					<rect
						x={drawRect.x}
						y={drawRect.y}
						width={drawRect.w}
						height={drawRect.h}
						rx="8"
						fill="white"
						fill-opacity="0.12"
						stroke="white"
						stroke-width="2"
						stroke-dasharray="6 4"
					/>
				{/if}
			</svg>

			{#if showLabels}
				<div class="pointer-events-none absolute inset-0" aria-hidden="true">
					{#each annotations as a (a.id)}
						{#if a.kind === 'box'}
							{@const c = coordsOf(a)}
							<span
								class="absolute flex max-w-[60%] items-center gap-1 truncate rounded-full bg-black/70 px-2 py-0.5 text-[11px] font-semibold text-white backdrop-blur-sm transition-opacity {dimming &&
								active !== a.id
									? 'opacity-40'
									: ''}"
								style:left="{px(c[0]) + 6}px"
								style:top="{py(c[1]) + 6}px"
							>
								<span class="size-1.5 shrink-0 rounded-full" style:background={overlayColor(a.category, colors)}></span>
								<span class="truncate">{labelFor ? labelFor(a) : a.label}</span>
							</span>
						{/if}
					{/each}
				</div>
			{/if}

			{#if drawMode}
				<div class="pointer-events-none absolute inset-x-0 top-0 flex justify-center p-3">
					<span class="rounded-full bg-black/75 px-3 py-1.5 text-xs font-medium text-white">{t('vision.draw_hint')}</span>
				</div>
			{/if}
		{/if}
	</div>

	{#if showPopover && activeAnn && anchor && !gesture}
		<div
			class="absolute z-20 animate-fade-up rounded-2xl bg-surface-3 p-3 text-text shadow-[0_12px_32px_rgba(0,0,0,0.4)] ring-1 ring-border"
			style:left="{anchor.left}px"
			style:width="{anchor.width}px"
			style:top={anchor.below ? `${anchor.top}px` : undefined}
			style:bottom={anchor.below ? undefined : `${anchor.bottom}px`}
			role="dialog"
			aria-label={activeAnn.label}
			tabindex="-1"
			onpointerenter={keepHover}
			onpointerleave={leave}
		>
			{#if popover}
				{@render popover(activeAnn)}
			{:else}
				<div class="flex items-center gap-2">
					<span class="size-2 shrink-0 rounded-full" style:background={overlayColor(activeAnn.category, colors)}></span>
					<p class="text-[15px] font-semibold">{defaultTitle(activeAnn)}</p>
				</div>
				{#if defaultDetail(activeAnn)}<p class="mt-1 text-[13px] leading-relaxed text-muted">{defaultDetail(activeAnn)}</p>{/if}
			{/if}
		</div>
	{/if}
</div>
