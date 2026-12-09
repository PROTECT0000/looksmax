<script lang="ts">
	// Card shell for a Today insight: muted title row (optionally a link), content below.
	import type { Snippet } from 'svelte';
	import { ChevronRight } from '@lucide/svelte';

	let { title, href, aside, children }: { title: string; href?: string; aside?: Snippet; children: Snippet } = $props();
</script>

<section class="rounded-[var(--radius-card)] bg-surface p-4" aria-label={title}>
	<div class="mb-3 flex min-h-6 items-center justify-between gap-2">
		{#if href}
			<a {href} class="-my-2 flex min-h-10 items-center gap-0.5 text-[13px] font-medium text-muted active:text-text">
				{title}<ChevronRight size={15} class="text-subtle" />
			</a>
		{:else}
			<h2 class="text-[13px] font-medium text-muted">{title}</h2>
		{/if}
		{#if aside}<div class="flex items-center gap-2 text-[13px] text-muted">{@render aside()}</div>{/if}
	</div>
	{@render children()}
</section>
