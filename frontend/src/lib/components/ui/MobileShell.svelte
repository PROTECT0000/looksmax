<script lang="ts">
	// Phone-width app frame. On desktop the app stays a centered 430px column over a neutral backdrop.
	import type { Snippet } from 'svelte';

	let { children, tabbar }: { children: Snippet; tabbar?: Snippet } = $props();
</script>

<div class="mx-auto flex min-h-dvh w-full max-w-[430px] flex-col bg-bg text-text shadow-[0_0_0_1px_var(--lm-border)] sm:my-0">
	<main class="flex-1 px-4 pt-[max(env(safe-area-inset-top),16px)] {tabbar ? 'pb-28' : 'pb-[max(env(safe-area-inset-bottom),16px)]'}">
		{@render children()}
	</main>
	{#if tabbar}
		{@render tabbar()}
	{/if}
</div>
