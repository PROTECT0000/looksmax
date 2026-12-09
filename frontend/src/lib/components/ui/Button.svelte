<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	type Variant = 'primary' | 'secondary' | 'ghost' | 'danger';
	let {
		children,
		variant = 'primary',
		loading = false,
		block = false,
		class: cls = '',
		disabled,
		...rest
	}: HTMLButtonAttributes & { children: Snippet; variant?: Variant; loading?: boolean; block?: boolean } = $props();

	const styles: Record<Variant, string> = {
		primary: 'bg-inverse text-inverse-text',
		secondary: 'bg-surface-2 text-text',
		ghost: 'bg-transparent text-text',
		danger: 'bg-negative text-white'
	};
</script>

<button
	class="inline-flex min-h-12 items-center justify-center gap-2 rounded-full px-5 text-[15px] font-semibold transition active:scale-[0.98] disabled:opacity-40 {styles[variant]} {block ? 'w-full' : ''} {cls}"
	disabled={disabled || loading}
	{...rest}
>
	{#if loading}
		<span class="size-4 animate-spin rounded-full border-2 border-current border-t-transparent"></span>
	{/if}
	{@render children()}
</button>
