<script lang="ts">
	// Line + dots + shaded range band, dashed grid, right axis, crosshair tooltip, optional range control.
	import { scaleLinear, scaleTime } from 'd3-scale';
	import { area, curveMonotoneX, line } from 'd3-shape';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import { fmt, fmtCompact, fmtDate, t, toDate } from '#lib/i18n/i18n.svelte.js';
	import { rangeDays, type RangeKey } from '#lib/util/date.js';
	import { lastDays, type TrendPoint } from './util.js';

	let {
		points,
		label,
		color = 'var(--lm-trend)',
		unit = '',
		digits = 1,
		height = 180,
		target = null,
		ranges,
		range = $bindable(),
		showDots = true,
		valueLabel,
		trendLabel,
		class: cls = ''
	}: {
		points: TrendPoint[];
		label: string;
		color?: string;
		unit?: string;
		digits?: number;
		height?: number;
		target?: number | null;
		/** When set, a range SegmentedControl is shown under the chart and filters the points. */
		ranges?: RangeKey[];
		range?: RangeKey;
		showDots?: boolean;
		valueLabel?: string;
		trendLabel?: string;
		class?: string;
	} = $props();

	const uid = $props.id();
	let width = $state(0);
	let active = $state<number | null>(null);
	const m = { top: 10, right: 44, bottom: 24, left: 4 };

	const data = $derived(ranges && range ? lastDays(points, rangeDays[range]) : points);
	const defined = $derived(data.filter((p) => num(p.trend) !== null || num(p.value) !== null));
	const enough = $derived(defined.length >= 2);

	function num(v: number | null | undefined): number | null {
		return typeof v === 'number' && Number.isFinite(v) ? v : null;
	}
	const lineVal = (p: TrendPoint) => num(p.trend) ?? num(p.value);

	const x = $derived.by(() => {
		const first = defined[0]?.date ?? '2000-01-01';
		const last = defined[defined.length - 1]?.date ?? '2000-01-02';
		return scaleTime()
			.domain([toDate(first), toDate(last)])
			.range([m.left + 6, Math.max(m.left + 7, width - m.right - 6)]);
	});
	const y = $derived.by(() => {
		const vals: number[] = [];
		for (const p of defined) for (const v of [p.value, p.trend, p.lo, p.hi]) if (num(v) !== null) vals.push(v as number);
		if (num(target) !== null) vals.push(target as number);
		let lo = Math.min(...vals);
		let hi = Math.max(...vals);
		if (!Number.isFinite(lo)) [lo, hi] = [0, 1];
		const pad = (hi - lo || Math.abs(hi) * 0.1 || 1) * 0.12;
		return scaleLinear()
			.domain([lo - pad, hi + pad])
			.nice(4)
			.range([height - m.bottom, m.top]);
	});
	const ticks = $derived(y.ticks(4));
	const tickDigits = $derived(ticks.length > 1 && Math.abs(ticks[1] - ticks[0]) < 1 ? 1 : 0);
	const compactAxis = $derived(ticks.length > 0 && Math.max(...ticks.map(Math.abs)) >= 10000);

	const linePath = $derived(
		line<TrendPoint>()
			.defined((p) => lineVal(p) !== null)
			.x((p) => x(toDate(p.date)))
			.y((p) => y(lineVal(p) as number))
			.curve(curveMonotoneX)(defined) ?? ''
	);
	const bandPath = $derived(
		area<TrendPoint>()
			.defined((p) => num(p.lo) !== null && num(p.hi) !== null)
			.x((p) => x(toDate(p.date)))
			.y0((p) => y(p.lo as number))
			.y1((p) => y(p.hi as number))
			.curve(curveMonotoneX)(defined) ?? ''
	);
	const xTicks = $derived.by(() => {
		if (defined.length < 2) return [];
		const idx = [0, Math.floor((defined.length - 1) / 2), defined.length - 1];
		return [...new Set(idx)].map((i) => defined[i]);
	});
	const dense = $derived(defined.length > 45);

	const latest = $derived(defined.length ? lineVal(defined[defined.length - 1]) : null);
	const summary = $derived(
		enough
			? t('chart.summary_trend', {
					label,
					count: defined.length,
					from: fmtDate(defined[0].date),
					to: fmtDate(defined[defined.length - 1].date),
					latest: `${fmt(latest ?? 0, digits)} ${unit}`
				})
			: `${label}: ${t('chart.no_data')}`
	);

	function nearest(px: number) {
		let best = 0;
		let bd = Infinity;
		defined.forEach((p, i) => {
			const d = Math.abs(x(toDate(p.date)) - px);
			if (d < bd) [bd, best] = [d, i];
		});
		return best;
	}
	function onmove(e: PointerEvent) {
		const r = (e.currentTarget as SVGElement).getBoundingClientRect();
		active = nearest(e.clientX - r.left);
	}
	function onkeydown(e: KeyboardEvent) {
		if (!enough) return;
		if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
			e.preventDefault();
			const cur = active ?? defined.length - 1;
			active = Math.max(0, Math.min(defined.length - 1, cur + (e.key === 'ArrowRight' ? 1 : -1)));
		} else if (e.key === 'Escape') active = null;
	}

	const ap = $derived(active !== null ? defined[active] : null);
	const apx = $derived(ap ? x(toDate(ap.date)) : 0);
</script>

<div class="flex flex-col gap-3 {cls}">
	<div class="relative w-full" style:height="{height}px" bind:clientWidth={width}>
		{#if width > 0}
			<!-- Focusable chart: arrow keys move the readout (keyboard equivalent of hover). -->
			<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
			<svg
				{width}
				{height}
				role="img"
				aria-labelledby="{uid}-t"
				tabindex="0"
				class="block touch-pan-y overflow-visible outline-none focus-visible:rounded-lg focus-visible:ring-2 focus-visible:ring-border"
				onpointermove={onmove}
				onpointerdown={onmove}
				onpointerleave={(e) => e.pointerType === 'mouse' && (active = null)}
				onfocus={() => enough && active === null && (active = defined.length - 1)}
				onblur={() => (active = null)}
				{onkeydown}
			>
				<title id="{uid}-t">{summary}</title>
				{#each ticks as tk (tk)}
					<line x1={m.left} x2={width - m.right} y1={y(tk)} y2={y(tk)} stroke="var(--lm-border)" stroke-dasharray="3 4" />
					<text x={width - m.right + 8} y={y(tk)} dy="0.32em" class="num fill-muted text-[11px]">
						{compactAxis ? fmtCompact(tk) : fmt(tk, tickDigits)}
					</text>
				{/each}
				{#if enough}
					{#if num(target) !== null}
						<line
							x1={m.left}
							x2={width - m.right}
							y1={y(target as number)}
							y2={y(target as number)}
							stroke="var(--lm-muted)"
							stroke-width="1.25"
							stroke-dasharray="5 4"
						/>
					{/if}
					{#if bandPath}<path d={bandPath} fill={color} opacity="0.14" />{/if}
					{#if showDots}
						{#each defined as p (p.date)}
							{#if num(p.value) !== null}
								<circle
									cx={x(toDate(p.date))}
									cy={y(p.value as number)}
									r={dense ? 2 : 3.5}
									fill={color}
									opacity={num(p.trend) !== null ? 0.55 : 1}
									stroke={dense ? 'none' : 'var(--lm-surface)'}
									stroke-width="2"
								/>
							{/if}
						{/each}
					{/if}
					<path d={linePath} fill="none" stroke={color} stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
					{@const lp = defined[defined.length - 1]}
					{#if lineVal(lp) !== null}
						<circle cx={x(toDate(lp.date))} cy={y(lineVal(lp) as number)} r="4.5" fill={color} stroke="var(--lm-surface)" stroke-width="2" />
					{/if}
					{#each xTicks as p (p.date)}
						<text x={x(toDate(p.date))} y={height - 6} text-anchor="middle" class="num fill-muted text-[11px]">{fmtDate(p.date)}</text>
					{/each}
					{#if ap}
						<line x1={apx} x2={apx} y1={m.top} y2={height - m.bottom} stroke="var(--lm-muted)" stroke-width="1" />
						{#if lineVal(ap) !== null}
							<circle cx={apx} cy={y(lineVal(ap) as number)} r="5" fill={color} stroke="var(--lm-surface)" stroke-width="2" />
						{/if}
					{/if}
				{:else}
					<text x={(width - m.right) / 2} y={height / 2} text-anchor="middle" class="fill-muted text-[13px]">{t('chart.no_data')}</text>
				{/if}
			</svg>
			{#if ap}
				<div
					class="pointer-events-none absolute top-0 z-10 min-w-28 rounded-xl bg-surface-3 px-3 py-2 text-xs shadow-lg"
					style:left="{Math.min(Math.max(apx - 56, 0), width - 128)}px"
					style:transform="translateY(-100%) translateY(-6px)"
				>
					<div class="text-muted">{fmtDate(ap.date, { weekday: 'short', day: 'numeric', month: 'short' })}</div>
					{#if num(ap.trend) !== null}
						<div class="mt-1 flex items-center gap-2">
							<span class="h-0.5 w-3 rounded-full" style:background={color}></span>
							<span class="num text-[15px] font-semibold text-text">{fmt(ap.trend as number, digits)}</span>
							<span class="text-muted">{trendLabel ?? unit}</span>
						</div>
					{/if}
					{#if num(ap.value) !== null}
						<div class="mt-0.5 flex items-center gap-2">
							<span class="size-2 rounded-full opacity-60" style:background={color}></span>
							<span class="num font-semibold text-text {num(ap.trend) !== null ? 'text-[13px]' : 'text-[15px]'}">{fmt(ap.value as number, digits)}</span>
							<span class="text-muted">{valueLabel ?? unit}</span>
						</div>
					{/if}
				</div>
			{/if}
		{/if}
	</div>
	{#if ranges && range}
		<SegmentedControl
			size="sm"
			label={label}
			options={ranges.map((r) => ({ value: r, label: t(`range.${r}`) }))}
			bind:value={range}
		/>
	{/if}
</div>
