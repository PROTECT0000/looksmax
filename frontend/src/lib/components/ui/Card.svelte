<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		children,
		class: cls = '',
		padded = true,
		tone = 'surface',
		...rest
	}: HTMLAttributes<HTMLDivElement> & {
		children: Snippet;
		padded?: boolean;
		tone?: 'surface' | 'surface-2' | 'outline';
	} = $props();

	const tones = { surface: 'bg-surface', 'surface-2': 'bg-surface-2', outline: 'ring-1 ring-inset ring-border' };
</script>

<div class="rounded-[var(--radius-card)] {tones[tone]} {padded ? 'p-4' : ''} {cls}" {...rest}>
	{@render children()}
</div>
