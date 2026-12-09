<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		label,
		hint,
		error,
		children,
		id,
		class: cls = ''
	}: { label: string; hint?: string; error?: string; children: Snippet; id?: string; class?: string } = $props();
</script>

<div class="flex flex-col gap-1.5 {cls}">
	{#if id}
		<label for={id} class="px-1 text-[13px] font-medium text-muted">{label}</label>
	{:else}
		<span class="px-1 text-[13px] font-medium text-muted">{label}</span>
	{/if}
	{@render children()}
	{#if error}
		<p class="px-1 text-[13px] text-negative" role="alert">{error}</p>
	{:else if hint}
		<p class="px-1 text-[13px] text-subtle">{hint}</p>
	{/if}
</div>
