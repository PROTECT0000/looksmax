<script lang="ts">
	import type { Snippet } from 'svelte';

	let { label, hint, children }: { label: string; hint?: string; children: Snippet } = $props();
</script>

<section class="flex flex-col gap-3">
	<div>
		<h2 class="text-[15px] font-semibold">{label}</h2>
		{#if hint}<p class="mt-0.5 text-[13px] text-muted">{hint}</p>{/if}
	</div>
	{@render children()}
</section>
