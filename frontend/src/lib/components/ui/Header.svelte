<script lang="ts">
	// Screen header: optional back button row, large title, subtitle, right-side actions.
	import type { Snippet } from 'svelte';
	import { ChevronLeft } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { session } from '#lib/api/session.svelte.js';

	let {
		title,
		subtitle,
		back,
		actions,
		eyebrow,
		profile = false,
		class: cls = ''
	}: {
		title: string;
		subtitle?: string;
		/** href for the back button, or true to go back in history. */
		back?: string | boolean;
		actions?: Snippet;
		eyebrow?: Snippet;
		/** Show the avatar button that opens the "Me" area (top-level tab screens). */
		profile?: boolean;
		class?: string;
	} = $props();

	const initial = $derived((session.user?.display_name || session.user?.email || '?').trim().charAt(0).toUpperCase());
</script>

<header class="mb-5 {cls}">
	{#if back}
		<div class="-ml-2 mb-1 flex h-11 items-center">
			{#if typeof back === 'string'}
				<a href={back} class="inline-flex h-11 items-center gap-0.5 rounded-full pr-3 pl-1 text-[15px] font-medium text-muted active:text-text">
					<ChevronLeft size={22} />{t('common.back')}
				</a>
			{:else}
				<button
					type="button"
					onclick={() => history.back()}
					class="inline-flex h-11 items-center gap-0.5 rounded-full pr-3 pl-1 text-[15px] font-medium text-muted active:text-text"
				>
					<ChevronLeft size={22} />{t('common.back')}
				</button>
			{/if}
		</div>
	{/if}
	<div class="flex items-end justify-between gap-3">
		<div class="min-w-0">
			{#if eyebrow}<div class="mb-1 text-[13px] font-medium text-muted">{@render eyebrow()}</div>{/if}
			<h1 class="text-[30px] leading-[1.1] font-semibold tracking-[-0.02em]">{title}</h1>
			{#if subtitle}<p class="mt-1 text-sm text-muted">{subtitle}</p>{/if}
		</div>
		{#if actions || profile}
			<div class="flex shrink-0 items-center gap-2 pb-0.5">
				{#if actions}{@render actions()}{/if}
				{#if profile}
					<a
						href="/me"
						class="grid size-10 place-items-center rounded-full bg-surface-2 text-[15px] font-semibold active:opacity-70"
						aria-label={t('nav.me')}
					>
						{initial}
					</a>
				{/if}
			</div>
		{/if}
	</div>
</header>
