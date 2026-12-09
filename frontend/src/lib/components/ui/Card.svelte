<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	let { children, class: cls = '', padded = true, ...rest }: HTMLAttributes<HTMLDivElement> & {
		children: Snippet;
		padded?: boolean;
	} = $props();
</script>

<div class="rounded-[var(--radius-card)] bg-surface {padded ? 'p-4' : ''} {cls}" {...rest}>
	{@render children()}
</div>
