<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import MobileShell from '#lib/components/ui/MobileShell.svelte';
	import { session } from '#lib/api/session.svelte.js';

	let { children }: { children: Snippet } = $props();

	// Already signed in (refresh cookie still valid): skip the form.
	$effect(() => {
		session.init().then(() => {
			const u = session.user;
			if (u) goto(u.onboarding_completed_at ? '/today' : `/onboarding/${Math.min(8, u.onboarding_step + 1)}`, { replaceState: true });
		});
	});
</script>

<MobileShell>{@render children()}</MobileShell>
