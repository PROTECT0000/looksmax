<script lang="ts">
	// A card to show the barber: high-contrast, screenshot-friendly, with copy/share actions.
	import { Copy, Share2 } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import type { BarberCard } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { card, styleName }: { card: BarberCard; styleName: string } = $props();

	const rows = $derived(
		(['top', 'sides', 'back', 'fade', 'clipper_guard', 'finish'] as const)
			.map((k) => ({ k, v: card[k] }))
			.filter((r) => r.v)
	);
	const text = $derived(
		[
			`${styleName}`,
			card.summary,
			...rows.map((r) => `${t(`me.hair.card.${r.k}`)}: ${r.v}`),
			card.ask_for ? `${t('me.hair.card.ask_for')}: "${card.ask_for}"` : ''
		]
			.filter(Boolean)
			.join('\n')
	);
	const canShare = typeof navigator !== 'undefined' && 'share' in navigator;

	async function copy() {
		try {
			await navigator.clipboard.writeText(text);
			toast.success(t('me.hair.copied'));
		} catch {
			toast.error(t('common.error'));
		}
	}
	async function share() {
		try {
			await navigator.share({ title: styleName, text });
		} catch {
			/* dismissed */
		}
	}
</script>

<div>
	<article class="relative overflow-hidden rounded-[24px] bg-inverse p-5 text-inverse-text">
		<div class="flex items-start justify-between gap-3">
			<div>
				<p class="text-xs font-medium opacity-60">{t('me.hair.card.title')}</p>
				<h3 class="mt-0.5 text-[22px] leading-tight font-semibold tracking-tight">{styleName}</h3>
			</div>
			<svg viewBox="0 0 24 24" class="size-7 shrink-0 opacity-80" aria-hidden="true">
				<rect x="3" y="4" width="18" height="2.4" rx="1.2" fill="currentColor" />
				<rect x="5.5" y="10.8" width="13" height="2.4" rx="1.2" fill="currentColor" />
				<rect x="8" y="17.6" width="8" height="2.4" rx="1.2" fill="currentColor" />
			</svg>
		</div>
		{#if card.summary}<p class="mt-3 text-[14px] leading-relaxed opacity-80">{card.summary}</p>{/if}
		<dl class="mt-4 grid grid-cols-2 gap-x-4 gap-y-3 border-t border-current/15 pt-4">
			{#each rows as r (r.k)}
				<div class={r.k === 'finish' || r.v.length > 28 ? 'col-span-2' : ''}>
					<dt class="text-[11px] font-medium opacity-55">{t(`me.hair.card.${r.k}`)}</dt>
					<dd class="mt-0.5 text-[15px] leading-snug font-semibold">{r.v}</dd>
				</div>
			{/each}
		</dl>
		{#if card.ask_for}
			<div class="mt-4 rounded-2xl bg-inverse-text/8 p-3.5">
				<p class="text-[11px] font-medium opacity-55">{t('me.hair.card.ask_for')}</p>
				<p class="mt-1 text-[15px] leading-snug font-medium">“{card.ask_for}”</p>
			</div>
		{/if}
	</article>
	<div class="mt-3 flex gap-2">
		<Button variant="secondary" class="flex-1" onclick={copy}><Copy size={16} />{t('me.hair.copy')}</Button>
		{#if canShare}<Button variant="secondary" class="flex-1" onclick={share}><Share2 size={16} />{t('me.hair.share')}</Button>{/if}
	</div>
</div>
