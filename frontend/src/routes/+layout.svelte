<script lang="ts">
	import '../app.css';
	import favicon from '#lib/assets/favicon.svg';
	import { afterNavigate } from '$app/navigation';
	import Toast from '#lib/components/ui/Toast.svelte';
	import { track } from '#lib/analytics/track.js';
	import { locale } from '#lib/i18n/i18n.svelte.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	// screen_view for every navigation. `screen` is the route id without groups (never raw paths with ids),
	// e.g. "/(app)/me/analysis/[id]" -> "me/analysis/[id]"; the landing page is "landing".
	afterNavigate((nav) => {
		const id = nav.to?.route.id;
		if (!id) return;
		const screen = id.replace(/\/\([^)]+\)/g, '').replace(/^\//, '') || 'landing';
		track('screen_view', { screen });
	});

	$effect(() => {
		document.documentElement.lang = locale();
	});
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<link rel="apple-touch-icon" href="/icons/apple-touch-icon.png" />
	<title>Looksmax</title>
</svelte:head>

{@render children()}
<Toast />
