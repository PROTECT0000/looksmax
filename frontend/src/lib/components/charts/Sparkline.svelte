<script lang="ts">
	import { scaleLinear } from 'd3-scale';
	import { curveMonotoneX, line } from 'd3-shape';

	let {
		values,
		color = 'var(--lm-trend)',
		width = 88,
		height = 32,
		label
	}: { values: number[]; color?: string; width?: number; height?: number; label: string } = $props();

	const x = $derived(scaleLinear().domain([0, Math.max(1, values.length - 1)]).range([3, width - 4]));
	const y = $derived.by(() => {
		const lo = Math.min(...values);
		const hi = Math.max(...values);
		const pad = (hi - lo || 1) * 0.15;
		return scaleLinear().domain([lo - pad, hi + pad]).range([height - 3, 3]);
	});
	const d = $derived(values.length > 1 ? (line<number>().x((_, i) => x(i)).y((v) => y(v)).curve(curveMonotoneX)(values) ?? '') : '');
</script>

<svg {width} {height} role="img" aria-label={label} class="overflow-visible">
	<title>{label}</title>
	{#if d}
		<path {d} fill="none" stroke={color} stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
		<circle cx={x(values.length - 1)} cy={y(values[values.length - 1])} r="3.5" fill={color} stroke="var(--lm-surface)" stroke-width="2" />
	{/if}
</svg>
