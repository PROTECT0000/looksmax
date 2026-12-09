<script lang="ts">
	// A row inside a grouped list card. Renders as <a>, <button> or <div> depending on href/onclick.
	import type { Snippet } from 'svelte';
	import { ChevronRight } from '@lucide/svelte';

	let {
		title,
		subtitle,
		leading,
		trailing,
		href,
		onclick,
		chevron,
		danger = false,
		class: cls = ''
	}: {
		title: string;
		subtitle?: string;
		leading?: Snippet;
		trailing?: Snippet;
		href?: string;
		onclick?: () => void;
		chevron?: boolean;
		danger?: boolean;
		class?: string;
	} = $props();

	const interactive = $derived(!!href || !!onclick);
	const base = $derived(
		`flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left ${interactive ? 'transition-colors active:bg-surface-2' : ''} ${cls}`
	);
</script>

{#snippet body()}
	{#if leading}<span class="flex shrink-0 items-center">{@render leading()}</span>{/if}
	<span class="min-w-0 flex-1">
		<span class="block truncate text-[15px] font-medium {danger ? 'text-negative' : ''}">{title}</span>
		{#if subtitle}<span class="mt-0.5 block text-[13px] leading-snug text-muted">{subtitle}</span>{/if}
	</span>
	{#if trailing}<span class="flex shrink-0 items-center gap-2">{@render trailing()}</span>{/if}
	{#if chevron ?? interactive}<ChevronRight size={18} class="shrink-0 text-subtle" aria-hidden="true" />{/if}
{/snippet}

{#if href}
	<a {href} class={base}>{@render body()}</a>
{:else if onclick}
	<button type="button" class={base} {onclick}>{@render body()}</button>
{:else}
	<div class={base}>{@render body()}</div>
{/if}
