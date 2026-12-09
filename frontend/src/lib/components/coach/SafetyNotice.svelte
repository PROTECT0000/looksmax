<script lang="ts">
	import { HeartHandshake } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
</script>

<div class="flex w-full gap-3 rounded-[20px] bg-surface-2 p-4" role="note">
	<span class="grid size-9 shrink-0 place-items-center rounded-full bg-surface-3 text-trend"><HeartHandshake size={18} /></span>
	<div class="min-w-0">
		<p class="text-[14px] font-semibold">{t('coach.safety.title')}</p>
		<p class="mt-1 text-[13px] leading-relaxed text-muted">{t('coach.safety.body')}</p>
	</div>
</div>
