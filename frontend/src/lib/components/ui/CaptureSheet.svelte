<script lang="ts">
	// Opened by the camera FAB in the tab bar: quick entry points to every photo feature.
	import { goto } from '$app/navigation';
	import { Camera, Droplet, FlaskConical, ScanLine } from '@lucide/svelte';
	import BottomSheet from './BottomSheet.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { track } from '#lib/analytics/track.js';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	const items = [
		{ key: 'foodlens', href: '/nutrition/lens', icon: ScanLine, color: 'var(--lm-data)' },
		{ key: 'progress', href: '/me/progress?capture=1', icon: Camera, color: 'var(--lm-trend)' },
		{ key: 'product', href: '/me/skin?scan=1', icon: FlaskConical, color: 'var(--lm-fat)' },
		{ key: 'skin', href: '/me/skin?log=1', icon: Droplet, color: 'var(--lm-protein)' }
	];

	function go(item: (typeof items)[number]) {
		open = false;
		track('feature_opened', { feature: `capture_${item.key}` });
		goto(item.href);
	}
</script>

<BottomSheet bind:open title={t('capture.title')}>
	<div class="grid grid-cols-2 gap-3 pb-2">
		{#each items as item (item.key)}
			{@const Icon = item.icon}
			<button
				type="button"
				class="flex min-h-36 flex-col justify-between rounded-[20px] bg-surface-2 p-4 text-left transition active:scale-[0.98] active:bg-surface-3"
				onclick={() => go(item)}
			>
				<span class="grid size-11 place-items-center rounded-full bg-surface-3">
					<Icon size={20} style="color: {item.color}" />
				</span>
				<span>
					<span class="block text-[15px] font-semibold">{t(`capture.${item.key}`)}</span>
					<span class="mt-0.5 block text-xs leading-snug text-muted">{t(`capture.${item.key}_sub`)}</span>
				</span>
			</button>
		{/each}
	</div>
</BottomSheet>
