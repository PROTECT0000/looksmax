<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import MobileShell from '#lib/components/ui/MobileShell.svelte';
	import TabBar from '#lib/components/ui/TabBar.svelte';
	import CaptureSheet from '#lib/components/ui/CaptureSheet.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import { session } from '#lib/api/session.svelte.js';

	let { children }: { children: Snippet } = $props();

	$effect(() => {
		session.init().then(() => {
			if (!session.user) goto('/login');
			else if (!session.user.onboarding_completed_at) goto(`/onboarding/${Math.min(8, Math.max(1, session.user.onboarding_step + 1))}`);
		});
	});

	let captureOpen = $state(false);
	// Full-screen flows (active workout session) hide the tab bar.
	const immersive = $derived(page.route.id?.includes('/train/session') ?? false);
</script>

{#snippet tabbar()}
	<TabBar onCamera={() => (captureOpen = true)} />
{/snippet}

<MobileShell tabbar={immersive ? undefined : tabbar}>
	{#if session.ready && session.user}
		{@render children()}
	{:else}
		<div class="flex flex-col gap-4 pt-10">
			<Skeleton class="h-9 w-40" />
			<Skeleton class="h-40 w-full" rounded="rounded-[22px]" />
			<Skeleton class="h-24 w-full" rounded="rounded-[22px]" />
		</div>
	{/if}
</MobileShell>
<CaptureSheet bind:open={captureOpen} />
