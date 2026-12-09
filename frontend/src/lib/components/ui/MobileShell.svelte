<script lang="ts">
	// Phone-width app frame. On desktop the app stays a centered 430px column over a neutral backdrop.
	import type { Snippet } from 'svelte';

	let { children, tabbar, padded = true }: { children: Snippet; tabbar?: Snippet; padded?: boolean } = $props();
</script>

<div class="mx-auto flex min-h-dvh w-full max-w-[430px] flex-col bg-bg text-text sm:shadow-[0_0_0_1px_var(--lm-border)]">
	<main
		class="flex-1 {padded ? 'px-4' : ''} pt-[max(env(safe-area-inset-top),16px)] {tabbar ? 'pb-[calc(max(env(safe-area-inset-bottom),8px)+96px)]' : 'pb-[max(env(safe-area-inset-bottom),16px)]'}"
	>
		{@render children()}
	</main>
	{#if tabbar}
		{@render tabbar()}
	{/if}
</div>
