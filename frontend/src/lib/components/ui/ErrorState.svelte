<script lang="ts">
	import { CloudOff } from '@lucide/svelte';
	import Button from './Button.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { errorMessage } from '#lib/api/resource.svelte.js';

	let { error, message, onretry, class: cls = '' }: { error?: unknown; message?: string; onretry?: () => void; class?: string } = $props();
	const text = $derived(
		message ?? (typeof navigator !== 'undefined' && !navigator.onLine ? t('common.offline') : errorMessage(error, t('ui.error_default')))
	);
</script>

<div class="flex flex-col items-center px-6 py-10 text-center {cls}" role="alert">
	<div class="mb-4 grid size-14 place-items-center rounded-full bg-surface-2 text-muted"><CloudOff size={24} strokeWidth={1.8} /></div>
	<p class="max-w-[32ch] text-[15px] font-medium">{text}</p>
	{#if onretry}
		<Button variant="secondary" size="sm" class="mt-4" onclick={onretry}>{t('common.retry')}</Button>
	{/if}
</div>
