<script lang="ts">
	// Label, big number with a small muted unit, optional delta (arrow + color by whether the direction is good).
	import type { Snippet } from 'svelte';
	import { ArrowDown, ArrowUp } from '@lucide/svelte';
	import { fmt } from '#lib/i18n/i18n.svelte.js';

	let {
		label,
		value,
		unit = '',
		digits = 0,
		delta = null,
		deltaUnit = '',
		deltaDigits = 1,
		goodDirection = 'up',
		deltaLabel = '',
		size = 'md',
		children,
		class: cls = ''
	}: {
		label: string;
		value: number | string | null | undefined;
		unit?: string;
		digits?: number;
		delta?: number | null;
		deltaUnit?: string;
		deltaDigits?: number;
		/** Which direction is an improvement: colors the delta. 'none' keeps it neutral. */
		goodDirection?: 'up' | 'down' | 'none';
		/** e.g. "vs last week" */
		deltaLabel?: string;
		size?: 'sm' | 'md' | 'lg';
		children?: Snippet;
		class?: string;
	} = $props();

	const shown = $derived(value === null || value === undefined ? '–' : typeof value === 'number' ? fmt(value, digits) : value);
	const deltaTone = $derived.by(() => {
		if (delta === null || delta === 0 || goodDirection === 'none') return 'text-muted';
		const good = goodDirection === 'up' ? delta > 0 : delta < 0;
		return good ? 'text-positive' : 'text-negative';
	});
	const sizes = { sm: 'text-2xl', md: 'text-[32px]', lg: 'text-[44px]' };
</script>

<div class="flex min-w-0 flex-col {cls}">
	<span class="text-[13px] font-medium text-muted">{label}</span>
	<span class="num mt-1 flex items-baseline gap-1 leading-none font-semibold tracking-tight {sizes[size]}">
		{shown}
		{#if unit}<span class="text-[13px] font-medium tracking-normal text-muted">{unit}</span>{/if}
	</span>
	{#if delta !== null && delta !== undefined}
		<span class="num mt-1.5 inline-flex items-center gap-0.5 text-[13px] font-medium {deltaTone}">
			{#if delta > 0}<ArrowUp size={13} strokeWidth={2.5} aria-hidden="true" />{:else if delta < 0}<ArrowDown
					size={13}
					strokeWidth={2.5}
					aria-hidden="true"
				/>{/if}
			{fmt(Math.abs(delta), deltaDigits)}{deltaUnit}
			{#if deltaLabel}<span class="ml-1 text-muted">{deltaLabel}</span>{/if}
		</span>
	{/if}
	{#if children}<div class="mt-2">{@render children()}</div>{/if}
</div>
