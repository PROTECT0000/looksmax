<script lang="ts">
	// Progress ring (calories vs target, a score out of 10). Center content via snippet or value/unit props.
	import type { Snippet } from 'svelte';
	import { fmt } from '#lib/i18n/i18n.svelte.js';

	let {
		value,
		max,
		color = 'var(--lm-energy)',
		size = 128,
		stroke = 10,
		label,
		unit = '',
		digits = 0,
		center,
		class: cls = ''
	}: {
		value: number;
		max: number;
		color?: string;
		size?: number;
		stroke?: number;
		label: string;
		unit?: string;
		digits?: number;
		center?: Snippet;
		class?: string;
	} = $props();

	const r = $derived((size - stroke) / 2);
	const c = $derived(2 * Math.PI * r);
	const ratio = $derived(max > 0 ? Math.max(0, value / max) : 0);
	const main = $derived(Math.min(1, ratio));
	const over = $derived(Math.min(1, Math.max(0, ratio - 1)));
</script>

<div class="relative inline-grid shrink-0 place-items-center {cls}" style:width="{size}px" style:height="{size}px">
	<svg width={size} height={size} viewBox="0 0 {size} {size}" role="img" aria-label="{label}: {fmt(value, digits)} / {fmt(max, digits)} {unit}" class="-rotate-90">
		<circle cx={size / 2} cy={size / 2} {r} fill="none" stroke="var(--lm-surface-3)" stroke-width={stroke} />
		<circle
			cx={size / 2}
			cy={size / 2}
			{r}
			fill="none"
			stroke={color}
			stroke-width={stroke}
			stroke-linecap="round"
			stroke-dasharray={c}
			stroke-dashoffset={c * (1 - main)}
			class="transition-[stroke-dashoffset] duration-700 ease-[var(--ease-out-quint)]"
		/>
		{#if over > 0}
			<circle
				cx={size / 2}
				cy={size / 2}
				{r}
				fill="none"
				stroke="var(--lm-negative)"
				stroke-width={stroke}
				stroke-linecap="round"
				stroke-dasharray={c}
				stroke-dashoffset={c * (1 - over)}
				opacity="0.85"
			/>
		{/if}
	</svg>
	<div class="absolute inset-0 grid place-items-center text-center">
		{#if center}
			{@render center()}
		{:else}
			<div class="flex flex-col items-center leading-none">
				<span class="num font-semibold tracking-tight" style:font-size="{Math.round(size * 0.22)}px">{fmt(value, digits)}</span>
				{#if unit}<span class="mt-1 text-xs font-medium text-muted">{unit}</span>{/if}
			</div>
		{/if}
	</div>
</div>
