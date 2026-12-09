<script lang="ts">
	// Vertical bars (≤24px, 4px rounded tops, square baseline), dashed target line, right axis, tap/hover readout.
	import { scaleBand, scaleLinear } from 'd3-scale';
	import { fmt, fmtCompact, t } from '#lib/i18n/i18n.svelte.js';

	export interface Bar {
		key: string;
		label: string;
		value: number;
		/** Long label for the tooltip / accessible name. */
		title?: string;
	}

	let {
		bars,
		label,
		color = 'var(--lm-data)',
		target = null,
		unit = '',
		digits = 0,
		height = 160,
		class: cls = ''
	}: {
		bars: Bar[];
		label: string;
		color?: string;
		target?: number | null;
		unit?: string;
		digits?: number;
		height?: number;
		class?: string;
	} = $props();

	const uid = $props.id();
	let width = $state(0);
	let active = $state<number | null>(null);
	const m = { top: 12, right: 44, bottom: 24, left: 0 };

	const x = $derived(
		scaleBand<string>()
			.domain(bars.map((b) => b.key))
			.range([m.left, Math.max(m.left + 1, width - m.right)])
			.paddingInner(0.3)
			.paddingOuter(0.15)
	);
	const y = $derived(
		scaleLinear()
			.domain([0, Math.max(1, ...bars.map((b) => b.value), target ?? 0) * 1.08])
			.nice(3)
			.range([height - m.bottom, m.top])
	);
	const ticks = $derived(y.ticks(3));
	// One number style per axis: compact for every tick once the axis reaches 10,000.
	const compactAxis = $derived(ticks.length > 0 && Math.max(...ticks) >= 10000);
	const tickText = (v: number) => (compactAxis ? fmtCompact(v) : fmt(v));
	// Hide a tick label that would collide with the target label.
	const nearTarget = (v: number) => target !== null && target > 0 && Math.abs(y(v) - y(target)) < 12;
	const bw = $derived(Math.min(24, x.bandwidth()));
	const labelEvery = $derived(Math.ceil(bars.length / 8));

	function barPath(b: Bar) {
		const cx = (x(b.key) ?? 0) + x.bandwidth() / 2;
		const x0 = cx - bw / 2;
		const y0 = y(0);
		const y1 = y(b.value);
		const h = y0 - y1;
		if (h <= 0) return '';
		const r = Math.min(4, h, bw / 2);
		return `M${x0},${y0} V${y1 + r} Q${x0},${y1} ${x0 + r},${y1} H${x0 + bw - r} Q${x0 + bw},${y1} ${x0 + bw},${y1 + r} V${y0} Z`;
	}

	const summary = $derived(
		bars.length
			? t('chart.summary_bars', { label, count: bars.length, latest: `${fmt(bars[bars.length - 1].value, digits)} ${unit}` })
			: `${label}: ${t('chart.no_data')}`
	);

	function onkeydown(e: KeyboardEvent) {
		if (!bars.length) return;
		if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
			e.preventDefault();
			const cur = active ?? bars.length - 1;
			active = Math.max(0, Math.min(bars.length - 1, cur + (e.key === 'ArrowRight' ? 1 : -1)));
		} else if (e.key === 'Escape') active = null;
	}
	const ab = $derived(active !== null ? bars[active] : null);
	const abx = $derived(ab ? (x(ab.key) ?? 0) + x.bandwidth() / 2 : 0);
</script>

<div class="relative w-full {cls}" style:height="{height}px" bind:clientWidth={width}>
	{#if width > 0}
		<!-- Focusable chart: arrow keys move the readout (keyboard equivalent of hover). -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
		<svg
			{width}
			{height}
			role="img"
			aria-labelledby="{uid}-t"
			tabindex="0"
			class="block overflow-visible outline-none focus-visible:rounded-lg focus-visible:ring-2 focus-visible:ring-border"
			{onkeydown}
			onfocus={() => bars.length && active === null && (active = bars.length - 1)}
			onblur={() => (active = null)}
		>
			<title id="{uid}-t">{summary}</title>
			{#each ticks as tk (tk)}
				<line x1={m.left} x2={width - m.right} y1={y(tk)} y2={y(tk)} stroke="var(--lm-border)" stroke-dasharray={tk === 0 ? undefined : '3 4'} />
				{#if !nearTarget(tk)}<text x={width - m.right + 8} y={y(tk)} dy="0.32em" class="num fill-muted text-[11px]">{tickText(tk)}</text>{/if}
			{/each}
			{#each bars as b, i (b.key)}
				<path d={barPath(b)} fill={color} opacity={active === null || active === i ? 1 : 0.45} class="transition-opacity" />
				<rect
					x={x(b.key)}
					y={m.top}
					width={x.bandwidth()}
					height={height - m.top - m.bottom}
					fill="transparent"
					role="presentation"
					onpointerenter={() => (active = i)}
					onpointerdown={() => (active = active === i ? null : i)}
					onpointerleave={(e) => e.pointerType === 'mouse' && (active = null)}
				/>
				{#if i % labelEvery === 0 || i === bars.length - 1}
					<text x={(x(b.key) ?? 0) + x.bandwidth() / 2} y={height - 6} text-anchor="middle" class="fill-muted text-[11px]">{b.label}</text>
				{/if}
			{/each}
			{#if target !== null && target > 0}
				<line x1={m.left} x2={width - m.right} y1={y(target)} y2={y(target)} stroke="var(--lm-text)" stroke-width="1.25" stroke-dasharray="5 4" opacity="0.7" />
				<text x={width - m.right + 8} y={y(target)} dy="0.32em" class="num fill-text text-[11px] font-semibold">{compactAxis ? fmtCompact(target) : fmt(target)}</text>
			{/if}
		</svg>
		{#if ab}
			<div
				class="pointer-events-none absolute top-0 z-10 rounded-xl bg-surface-3 px-3 py-2 text-xs shadow-lg"
				style:left="{Math.min(Math.max(abx - 50, 0), width - 110)}px"
				style:transform="translateY(-100%) translateY(-4px)"
			>
				<div class="text-muted">{ab.title ?? ab.label}</div>
				<div class="mt-0.5 flex items-baseline gap-1">
					<span class="num text-[15px] font-semibold text-text">{fmt(ab.value, digits)}</span><span class="text-muted">{unit}</span>
				</div>
			</div>
		{/if}
	{/if}
</div>
