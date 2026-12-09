<script lang="ts">
	// Grouped list card with hairline separators between rows, optional section title above.
	import type { Snippet } from 'svelte';

	let { title, children, class: cls = '' }: { title?: string; children: Snippet; class?: string } = $props();
</script>

<section class={cls}>
	{#if title}<h2 class="mb-2 px-1 text-[13px] font-medium text-muted">{title}</h2>{/if}
	<div class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
		{@render children()}
	</div>
</section>
