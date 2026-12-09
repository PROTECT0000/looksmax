<script lang="ts">
	let {
		value = $bindable(0),
		min = 0,
		max = 100,
		step = 1,
		label,
		color = 'var(--lm-text)',
		oninput,
		onchange
	}: {
		value?: number;
		min?: number;
		max?: number;
		step?: number;
		label: string;
		color?: string;
		oninput?: (v: number) => void;
		onchange?: (v: number) => void;
	} = $props();
	const fill = $derived(`${((value - min) / Math.max(1e-9, max - min)) * 100}%`);
</script>

<input
	type="range"
	class="range"
	{min}
	{max}
	{step}
	aria-label={label}
	style:--fill={fill}
	style:--accent={color}
	bind:value
	oninput={() => oninput?.(value)}
	onchange={() => onchange?.(value)}
/>
