<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'outline';
	type Size = 'md' | 'sm' | 'lg';
	let {
		children,
		variant = 'primary',
		size = 'md',
		loading = false,
		block = false,
		href,
		class: cls = '',
		disabled,
		type = 'button',
		...rest
	}: HTMLButtonAttributes & {
		children: Snippet;
		variant?: Variant;
		size?: Size;
		loading?: boolean;
		block?: boolean;
		/** Renders a link styled as a button. */
		href?: string;
	} = $props();

	const styles: Record<Variant, string> = {
		primary: 'bg-inverse text-inverse-text',
		secondary: 'bg-surface-2 text-text',
		ghost: 'bg-transparent text-text',
		outline: 'bg-transparent text-text ring-1 ring-inset ring-border',
		danger: 'bg-negative text-white'
	};
	const sizes: Record<Size, string> = {
		sm: 'min-h-11 px-4 text-sm',
		md: 'min-h-12 px-5 text-[15px]',
		lg: 'min-h-14 px-6 text-base'
	};
	const base = $derived(
		`inline-flex items-center justify-center gap-2 rounded-full font-semibold transition-[transform,opacity] duration-150 active:scale-[0.98] disabled:pointer-events-none disabled:opacity-40 select-none ${styles[variant]} ${sizes[size]} ${block ? 'w-full' : ''} ${cls}`
	);
</script>

{#if href}
	<a {href} class={base}>{@render children()}</a>
{:else}
	<button {type} class={base} disabled={disabled || loading} aria-busy={loading || undefined} {...rest}>
		{#if loading}
			<span class="size-4 animate-spin rounded-full border-2 border-current border-t-transparent" aria-hidden="true"></span>
		{/if}
		{@render children()}
	</button>
{/if}
