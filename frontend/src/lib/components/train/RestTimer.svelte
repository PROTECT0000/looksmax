<script lang="ts">
	// Rest countdown pinned to the bottom of the active session. Based on an end timestamp so it survives
	// backgrounding; vibrates (where supported) and calls ondone when it reaches zero.
	import { fly } from 'svelte/transition';
	import Ring from '#lib/components/charts/Ring.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { haptic } from '#lib/util/haptics.js';
	import { clock } from './util.js';

	let { endsAt = $bindable(null), total = $bindable(90), ondone }: { endsAt?: number | null; total?: number; ondone?: () => void } = $props();

	let now = $state(Date.now());
	const left = $derived(endsAt ? Math.max(0, (endsAt - now) / 1000) : 0);

	$effect(() => {
		if (!endsAt) return;
		const id = setInterval(() => {
			now = Date.now();
			if (endsAt && now >= endsAt) {
				endsAt = null;
				haptic([200, 100, 200]);
				ondone?.();
			}
		}, 250);
		return () => clearInterval(id);
	});

	function add(sec: number) {
		if (!endsAt) return;
		endsAt += sec * 1000;
		total += sec;
	}
</script>

{#if endsAt}
	<div
		class="fixed inset-x-0 bottom-0 z-40 mx-auto w-full max-w-[430px] px-3 pb-[max(env(safe-area-inset-bottom),12px)]"
		transition:fly={{ y: 120, duration: 220 }}
		role="timer"
		aria-live="off"
		aria-label={t('train.rest_timer')}
	>
		<div class="flex items-center gap-4 rounded-[24px] bg-surface-2 p-3 pr-4 shadow-[0_-4px_32px_rgba(0,0,0,0.45)] ring-1 ring-border">
			<Ring value={left} max={total} label={t('train.rest_timer')} size={64} stroke={6} color="var(--lm-data)">
				{#snippet center()}<span class="num text-[15px] font-semibold">{clock(left)}</span>{/snippet}
			</Ring>
			<div class="min-w-0 flex-1">
				<p class="text-[15px] font-semibold">{t('train.resting')}</p>
				<p class="text-xs text-muted">{t('train.rest_hint')}</p>
			</div>
			<button type="button" class="num min-h-11 rounded-full bg-surface-3 px-3.5 text-sm font-semibold" onclick={() => add(15)}>+15{t('unit.sec')}</button>
			<button type="button" class="min-h-11 rounded-full bg-inverse px-3.5 text-sm font-semibold text-inverse-text" onclick={() => (endsAt = null)}>{t('train.skip')}</button>
		</div>
	</div>
{/if}
