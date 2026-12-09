<script lang="ts">
	// Tool activity chips. Live runs show every chip; finished/persisted groups collapse to a summary toggle.
	import { Check, ChevronDown, Wrench, X } from '@lucide/svelte';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import type { ToolBlock } from './chat.svelte.js';

	let { tools, collapsed = false }: { tools: ToolBlock[]; collapsed?: boolean } = $props();
	let open = $state(false);
	const running = $derived(tools.some((x) => x.status === 'running'));
	const show = $derived(!collapsed || open || running);

	function label(x: ToolBlock) {
		return tOr(`tool.${x.name}`, x.label || t('tool.generic'));
	}
</script>

<div class="flex flex-col items-start gap-1.5">
	{#if collapsed && !running}
		<button
			type="button"
			class="inline-flex min-h-8 items-center gap-1.5 rounded-full px-2 text-xs font-medium text-muted active:bg-surface-2"
			aria-expanded={open}
			onclick={() => (open = !open)}
		>
			<Wrench size={13} />
			{t('coach.tools_used', { n: tools.length })}
			<ChevronDown size={13} class="transition-transform {open ? 'rotate-180' : ''}" />
		</button>
	{/if}
	{#if show}
		<div class="flex flex-wrap gap-1.5">
			{#each tools as x (x.id)}
				<span class="inline-flex min-h-8 animate-fade-up items-center gap-1.5 rounded-full bg-surface-2 px-3 text-xs font-medium text-muted">
					{#if x.status === 'running'}
						<span class="size-3 animate-spin rounded-full border-[1.5px] border-muted border-t-transparent" aria-hidden="true"></span>
					{:else if x.status === 'error'}
						<X size={13} class="text-negative" aria-hidden="true" />
					{:else}
						<Check size={13} class="text-positive" aria-hidden="true" />
					{/if}
					<span class={x.status === 'running' ? 'text-text' : ''}>{label(x)}</span>
				</span>
			{/each}
		</div>
	{/if}
</div>
