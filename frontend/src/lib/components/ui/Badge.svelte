<script lang="ts">
	// Small status pill: tinted background + colored dot; the text stays in the text ink.
	import type { Snippet } from 'svelte';

	export type Tone = 'neutral' | 'positive' | 'negative' | 'warning' | 'data' | 'trend' | 'energy';
	let { tone = 'neutral', children, dot = true, class: cls = '' }: { tone?: Tone; children: Snippet; dot?: boolean; class?: string } =
		$props();

	const colors: Record<Tone, string> = {
		neutral: 'var(--lm-muted)',
		positive: 'var(--lm-positive)',
		negative: 'var(--lm-negative)',
		warning: 'var(--lm-warning)',
		data: 'var(--lm-data)',
		trend: 'var(--lm-trend)',
		energy: 'var(--lm-energy)'
	};
</script>

<span
	class="inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium whitespace-nowrap text-text {cls}"
	style:background="color-mix(in oklab, {colors[tone]} 16%, transparent)"
>
	{#if dot}<span class="size-1.5 rounded-full" style:background={colors[tone]} aria-hidden="true"></span>{/if}
	{@render children()}
</span>
