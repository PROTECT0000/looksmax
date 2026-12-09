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
				class="relative flex min-h-36 flex-col justify-start overflow-hidden rounded-[20px] p-4 text-left ring-1 ring-white/[0.04] transition active:scale-[0.98]"
				style:background="radial-gradient(120% 90% at 100% 100%, color-mix(in oklab, {item.color} 22%, transparent), transparent 70%), color-mix(in oklab, {item.color} 7%, var(--lm-surface-2))"
				onclick={() => go(item)}
			>
				<!-- The icon is a large watermark blended into the card background. -->
				<span class="pointer-events-none absolute -right-6 -bottom-8 opacity-[0.2]" style:color={item.color} aria-hidden="true">
					<Icon size={100} strokeWidth={1.25} />
				</span>
				<span class="relative block text-[15px] font-semibold">{t(`capture.${item.key}`)}</span>
				<span class="relative mt-1 block max-w-[72%] text-xs leading-snug text-muted">{t(`capture.${item.key}_sub`)}</span>
			</button>
		{/each}
	</div>
</BottomSheet>
