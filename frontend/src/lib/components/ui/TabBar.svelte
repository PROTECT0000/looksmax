<script lang="ts">
	import { page } from '$app/state';
	import { Apple, Camera, Dumbbell, Sun } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';

	let { onCamera }: { onCamera?: () => void } = $props();

	const tabs = [
		{ href: '/today', key: 'nav.today', icon: Sun },
		{ href: '/nutrition', key: 'nav.nutrition', icon: Apple },
		{ href: '/train', key: 'nav.train', icon: Dumbbell },
		{ href: '/coach', key: 'nav.coach', icon: null }
	];
	const left = tabs.slice(0, 2);
	const right = tabs.slice(2);
	const active = (href: string) => page.url.pathname.startsWith(href);
</script>

{#snippet tab(item: (typeof tabs)[number])}
	{@const Icon = item.icon}
	{@const on = active(item.href)}
	<a
		href={item.href}
		class="flex min-h-12 flex-col items-center justify-center gap-1 text-[11px] font-medium transition-colors {on ? 'text-text' : 'text-muted'}"
		aria-current={on ? 'page' : undefined}
	>
		{#if Icon}
			<Icon size={22} strokeWidth={on ? 2.4 : 1.8} />
		{:else}
			<!-- Coach uses the AI mark; it inherits the tab's muted/active text color. -->
			<AiSparkle size={22} />
		{/if}
		<span>{t(item.key)}</span>
	</a>
{/snippet}

<nav
	class="fixed bottom-0 left-1/2 z-40 grid w-full max-w-[430px] -translate-x-1/2 grid-cols-5 items-center border-t border-border bg-bg/85 px-2 pt-1.5 pb-[max(env(safe-area-inset-bottom),8px)] backdrop-blur-xl"
	aria-label={t('nav.main')}
>
	{#each left as item (item.href)}{@render tab(item)}{/each}
	<button
		type="button"
		onclick={onCamera}
		class="-mt-7 grid size-[58px] shrink-0 place-items-center justify-self-center rounded-full bg-inverse text-inverse-text shadow-[0_6px_24px_rgba(0,0,0,0.45)] ring-4 ring-bg transition active:scale-95"
		aria-label={t('nav.camera')}
		aria-haspopup="dialog"
	>
		<Camera size={24} strokeWidth={2.2} />
	</button>
	{#each right as item (item.href)}{@render tab(item)}{/each}
</nav>
