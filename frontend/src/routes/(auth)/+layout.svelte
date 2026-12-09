<script lang="ts">
	import type { Snippet } from 'svelte';
	import MobileShell from '#lib/components/ui/MobileShell.svelte';

	let { children }: { children: Snippet } = $props();
</script>

<MobileShell>{@render children()}</MobileShell>
