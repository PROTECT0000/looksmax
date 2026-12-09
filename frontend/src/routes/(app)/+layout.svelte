<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import MobileShell from '#lib/components/ui/MobileShell.svelte';
	import TabBar from '#lib/components/ui/TabBar.svelte';
	import { session } from '#lib/api/session.svelte.js';

	let { children }: { children: Snippet } = $props();

	$effect(() => {
		session.init().then(() => {
			if (!session.user) goto('/login');
			else if (!session.user.onboarding_completed_at) goto(`/onboarding/${Math.max(1, session.user.onboarding_step + 1)}`);
		});
	});

	// The camera button opens the capture sheet (Food Lens, progress photo, product scan) — implemented in Wave 1.
	let captureOpen = $state(false);
</script>

<MobileShell>
	{#if session.ready && session.user}
		{@render children()}
	{/if}
	{#snippet tabbar()}
		<TabBar onCamera={() => (captureOpen = true)} />
	{/snippet}
</MobileShell>
