<script lang="ts">
	import { page } from '$app/state';
	import CoachChat from '#lib/components/coach/CoachChat.svelte';
</script>

{#key page.params.id}
	<CoachChat id={page.params.id ?? 'new'} />
{/key}
