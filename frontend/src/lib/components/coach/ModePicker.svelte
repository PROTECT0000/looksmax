<script lang="ts">
	// Header title that doubles as a mode picker: "Coach Standard ▾" / "Coach Instant ▾".
	import { Check, ChevronDown } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { instant, onchange }: { instant: boolean; onchange: (instant: boolean) => void } = $props();

	let open = $state(false);
	let root: HTMLDivElement | undefined = $state();

	const modes = [
		{ instant: false, key: 'standard' },
		{ instant: true, key: 'instant' }
	] as const;

	function pick(v: boolean) {
		onchange(v);
		open = false;
	}

	// Close on outside tap or Escape.
	$effect(() => {
		if (!open) return;
		const onDown = (e: PointerEvent) => {
			if (root && !root.contains(e.target as Node)) open = false;
		};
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
		class="-ml-1 flex min-h-11 items-center gap-1 rounded-full px-1 active:opacity-60"
		aria-haspopup="menu"
		aria-expanded={open}
		onclick={() => (open = !open)}
	>
		<h1 class="text-[17px] font-semibold">
			{t('coach.title')} <span class="text-muted">{t(instant ? 'coach.mode.instant' : 'coach.mode.standard')}</span>
		</h1>
		<ChevronDown size={17} class="text-muted transition-transform {open ? 'rotate-180' : ''}" />
	</button>
	{#if open}
		<div role="menu" class="absolute top-full left-0 z-40 mt-1 w-64 animate-fade-up rounded-2xl bg-surface-3 p-1.5 shadow-[0_12px_32px_rgba(0,0,0,0.45)] ring-1 ring-border">
			{#each modes as m (m.key)}
				{@const on = m.instant === instant}
				<button
					type="button"
					role="menuitemradio"
					aria-checked={on}
					class="flex w-full items-start gap-3 rounded-xl px-3 py-2.5 text-left active:bg-surface-2 {on ? 'bg-surface-2' : ''}"
					onclick={() => pick(m.instant)}
				>
					<span class="min-w-0 flex-1">
						<span class="block text-[15px] font-semibold">{t('coach.title')} {t(`coach.mode.${m.key}`)}</span>
						<span class="mt-0.5 block text-[12px] leading-snug text-muted">{t(`coach.mode.${m.key}_desc`)}</span>
					</span>
					{#if on}<Check size={18} class="mt-0.5 shrink-0" />{/if}
				</button>
			{/each}
		</div>
	{/if}
</div>
