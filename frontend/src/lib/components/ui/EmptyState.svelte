<script lang="ts">
	import type { Component, Snippet } from 'svelte';

	let {
		icon: Icon,
		title,
		body,
		action,
		class: cls = ''
	}: { icon?: Component<{ size?: number; strokeWidth?: number }>; title: string; body?: string; action?: Snippet; class?: string } =
		$props();
</script>

<div class="flex flex-col items-center px-6 py-10 text-center {cls}">
	{#if Icon}
		<div class="mb-4 grid size-14 place-items-center rounded-full bg-surface-2 text-muted"><Icon size={24} strokeWidth={1.8} /></div>
	{/if}
	<h3 class="text-[17px] font-semibold">{title}</h3>
	{#if body}<p class="mt-1.5 max-w-[30ch] text-sm leading-relaxed text-muted">{body}</p>{/if}
	{#if action}<div class="mt-5">{@render action()}</div>{/if}
</div>
