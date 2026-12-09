<script lang="ts">
	// Circular icon-only action. Always pass a label (used as aria-label and tooltip).
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	type Variant = 'surface' | 'ghost' | 'inverse' | 'danger';
	let {
		children,
		label,
		variant = 'surface',
		size = 44,
		href,
		class: cls = '',
		type = 'button',
		...rest
	}: HTMLButtonAttributes & { children: Snippet; label: string; variant?: Variant; size?: 36 | 44 | 52; href?: string } = $props();

	const styles: Record<Variant, string> = {
		surface: 'bg-surface-2 text-text',
		ghost: 'bg-transparent text-text',
		inverse: 'bg-inverse text-inverse-text',
		danger: 'bg-surface-2 text-negative'
	};
	// Visual size may be 36px but the hit area stays ≥44px via the ::before pseudo-element.
	const base = $derived(
		`relative inline-grid shrink-0 place-items-center rounded-full transition active:scale-95 disabled:opacity-40 before:absolute before:-inset-1 before:content-[''] ${styles[variant]} ${cls}`
	);
</script>

{#if href}
	<a {href} class={base} style:width="{size}px" style:height="{size}px" aria-label={label} title={label}>{@render children()}</a>
{:else}
	<button {type} class={base} style:width="{size}px" style:height="{size}px" aria-label={label} title={label} {...rest}>
		{@render children()}
	</button>
{/if}
