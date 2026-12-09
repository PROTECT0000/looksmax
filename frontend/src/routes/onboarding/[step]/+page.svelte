<script lang="ts">
	import { page } from '$app/state';
	import MobileShell from '#lib/components/ui/MobileShell.svelte';
</script>

<MobileShell>
	<p class="text-muted">Onboarding step {page.params.step}</p>
</MobileShell>
