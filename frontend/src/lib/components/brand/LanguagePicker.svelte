<script lang="ts">
	// Flag button that opens a small language menu (landing page footer).
	import { Check, ChevronDown } from '@lucide/svelte';
	import Flag from './Flag.svelte';
	import { locale, setLocale, t } from '#lib/i18n/i18n.svelte.js';
	import type { Locale } from '#lib/api/types.js';

	const options: { value: Locale; label: string }[] = [
		{ value: 'en', label: 'English' },
		{ value: 'id', label: 'Bahasa Indonesia' }
	];
	let { up = false }: { up?: boolean } = $props();
	let open = $state(false);
	let root: HTMLElement | undefined = $state();

	$effect(() => {
		if (!open) return;
		const onDown = (e: PointerEvent) => !root?.contains(e.target as Node) && (open = false);
		const onKey = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		document.addEventListener('pointerdown', onDown);
		document.addEventListener('keydown', onKey);
		return () => {
			document.removeEventListener('pointerdown', onDown);
			document.removeEventListener('keydown', onKey);
		};
	});
</script>

<div class="relative" bind:this={root}>
	<button
		type="button"
		class="flex min-h-11 items-center gap-1.5 rounded-full px-3 text-muted hover:text-text"
		aria-haspopup="menu"
		aria-expanded={open}
		aria-label={t('landing.language')}
		onclick={() => (open = !open)}
	>
		<Flag code={locale()} />
		<ChevronDown size={15} />
	</button>
	{#if open}
		<div role="menu" class="absolute {up ? 'bottom-[calc(100%+6px)] left-0' : 'top-[calc(100%+6px)] right-0'} z-40 w-56 rounded-2xl bg-surface-2 p-1.5 shadow-[0_12px_32px_rgba(0,0,0,0.45)] ring-1 ring-border">
			{#each options as o (o.value)}
				<button
					type="button"
					role="menuitemradio"
					aria-checked={locale() === o.value}
					class="flex min-h-11 w-full items-center gap-3 rounded-xl px-3 text-left text-[14px] font-medium hover:bg-surface-3"
					onclick={() => {
						setLocale(o.value);
						open = false;
					}}
				>
					<Flag code={o.value} />
					<span class="flex-1">{o.label}</span>
					{#if locale() === o.value}<Check size={16} />{/if}
				</button>
			{/each}
		</div>
	{/if}
</div>
