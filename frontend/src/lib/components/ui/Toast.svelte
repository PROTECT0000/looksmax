<script lang="ts">
	// Toast host. Mounted once in the root layout; sits above the tab bar.
	import { fly } from 'svelte/transition';
	import { CircleAlert, CircleCheck, X, Zap } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from './toast.svelte.js';
</script>

<div
	class="pointer-events-none fixed inset-x-0 bottom-[calc(max(env(safe-area-inset-bottom),10px)+84px)] z-[60] mx-auto flex w-full max-w-[430px] flex-col items-center gap-2 px-4"
	aria-live="polite"
	role="status"
>
	{#each toast.items as item (item.id)}
		<div
			class="pointer-events-auto flex min-h-12 w-full items-center gap-2 rounded-2xl bg-inverse py-1.5 pr-1.5 pl-4 text-[14px] font-medium text-inverse-text shadow-xl"
			in:fly={{ y: 16, duration: 220 }}
			out:fly={{ y: 8, duration: 160 }}
		>
			{#if item.kind === 'success'}
				<CircleCheck size={18} class="shrink-0 text-positive" />
			{:else if item.kind === 'error'}
				<CircleAlert size={18} class="shrink-0 text-negative" />
			{:else if item.kind === 'xp'}
				<span class="animate-pop"><Zap size={18} class="shrink-0 fill-current text-fat" /></span>
			{/if}
			<span class="flex-1 py-1.5">{item.message}</span>
			{#if item.action}
				<button
					type="button"
					class="min-h-10 rounded-xl px-3 text-sm font-semibold underline-offset-2 hover:underline"
					onclick={() => {
						item.action?.run();
						toast.dismiss(item.id);
					}}>{item.action.label}</button
				>
			{/if}
			<button
				type="button"
				class="grid size-9 shrink-0 place-items-center rounded-full opacity-60 transition-opacity hover:opacity-100 active:opacity-100"
				aria-label={t('common.close')}
				onclick={() => toast.dismiss(item.id)}
			>
				<X size={16} strokeWidth={2.4} />
			</button>
		</div>
	{/each}
</div>
