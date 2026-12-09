<script lang="ts">
	// Radio list row: label (+ optional description) with a trailing radio indicator.
	import type { Snippet } from 'svelte';

	let {
		checked,
		label,
		description,
		onselect,
		leading,
		class: cls = ''
	}: {
		checked: boolean;
		label: string;
		description?: string;
		onselect: () => void;
		leading?: Snippet;
		class?: string;
	} = $props();
</script>

<button
	type="button"
	role="radio"
	aria-checked={checked}
	class="flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left transition-colors active:bg-surface-2 {cls}"
	onclick={onselect}
>
	{#if leading}{@render leading()}{/if}
	<span class="min-w-0 flex-1">
		<span class="block text-[15px] font-medium">{label}</span>
		{#if description}<span class="mt-0.5 block text-[13px] text-muted">{description}</span>{/if}
	</span>
	<span
		class="grid size-6 shrink-0 place-items-center rounded-full transition-colors {checked ? 'bg-inverse' : 'ring-2 ring-surface-3 ring-inset'}"
		aria-hidden="true"
	>
		{#if checked}<span class="size-2.5 rounded-full bg-inverse-text"></span>{/if}
	</span>
</button>
