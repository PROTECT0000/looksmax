<script lang="ts">
	import { page } from '$app/state';
	import { Activity, Apple, Camera, Dumbbell, MessageCircle, User } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { onCamera }: { onCamera?: () => void } = $props();

	const tabs = [
		{ href: '/today', key: 'nav.today', icon: Activity },
		{ href: '/nutrition', key: 'nav.nutrition', icon: Apple },
		{ href: '/train', key: 'nav.train', icon: Dumbbell },
		{ href: '/coach', key: 'nav.coach', icon: MessageCircle },
		{ href: '/me', key: 'nav.me', icon: User }
	];
	const left = tabs.slice(0, 2);
	const right = tabs.slice(2);
	const active = (href: string) => page.url.pathname.startsWith(href);
</script>

{#snippet tab(item: (typeof tabs)[number])}
	{@const Icon = item.icon}
	<a
		href={item.href}
		class="flex min-h-11 flex-1 flex-col items-center justify-center gap-1 text-[11px] font-medium transition-colors {active(item.href) ? 'text-text' : 'text-muted'}"
		aria-current={active(item.href) ? 'page' : undefined}
	>
		<Icon size={22} strokeWidth={active(item.href) ? 2.4 : 1.8} />
		<span>{t(item.key)}</span>
	</a>
{/snippet}

<nav
	class="fixed bottom-0 left-1/2 z-40 flex w-full max-w-[430px] -translate-x-1/2 items-center border-t border-border bg-bg/90 px-2 pt-2 pb-[max(env(safe-area-inset-bottom),10px)] backdrop-blur-xl"
	aria-label="Main"
>
	{#each left as item (item.href)}{@render tab(item)}{/each}
	<button
		type="button"
		onclick={onCamera}
		class="mx-1 -mt-6 grid size-14 shrink-0 place-items-center rounded-full bg-inverse text-inverse-text shadow-lg active:scale-95"
		aria-label={t('nav.camera')}
	>
		<Camera size={24} strokeWidth={2.2} />
	</button>
	{#each right as item (item.href)}{@render tab(item)}{/each}
</nav>
