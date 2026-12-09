<script lang="ts">
	// Decorative phone frame for the landing hero: dark bezel, dynamic island and a static status bar.
	// The screen is a fixed 280 x 606 CSS px canvas so the mock screens lay out the same at every size;
	// callers scale the whole frame with transforms.
	import type { Snippet } from 'svelte';

	let { children, class: cls = '' }: { children: Snippet; class?: string } = $props();
</script>

<div class="relative w-[300px] rounded-[48px] bg-[#1c1c1f] p-[10px] shadow-[0_40px_80px_-20px_rgba(0,0,0,0.9),inset_0_0_0_1px_rgba(255,255,255,0.08)] {cls}">
	<div class="relative h-[606px] w-[280px] overflow-hidden rounded-[38px] bg-bg text-text">
		<div class="absolute top-[10px] left-1/2 z-20 h-[26px] w-[86px] -translate-x-1/2 rounded-full bg-black"></div>
		<div class="num flex h-[46px] items-center justify-between px-7 pt-1 text-[13px] font-semibold" aria-hidden="true">
			<span>9:41</span>
			<span class="flex items-center gap-1.5">
				<svg width="17" height="11" viewBox="0 0 17 11" fill="currentColor"><rect x="0" y="7" width="3" height="4" rx="1" /><rect x="4.5" y="5" width="3" height="6" rx="1" /><rect x="9" y="2.5" width="3" height="8.5" rx="1" /><rect x="13.5" y="0" width="3" height="11" rx="1" /></svg>
				<svg width="24" height="11" viewBox="0 0 24 11" fill="none"><rect x="0.5" y="0.5" width="20" height="10" rx="3" stroke="currentColor" opacity="0.45" /><rect x="2" y="2" width="14" height="7" rx="1.6" fill="currentColor" /><rect x="22" y="3.5" width="1.6" height="4" rx="0.8" fill="currentColor" opacity="0.45" /></svg>
			</span>
		</div>
		{@render children()}
	</div>
</div>
