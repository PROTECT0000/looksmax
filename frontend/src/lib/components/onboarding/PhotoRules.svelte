<script lang="ts">
	// Do / don't rules for face photos. Mirrors the checks of the backend quality gate (prompt face_quality).
	import { Check, X } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	const dos = ['bare_face', 'light', 'eye_level', 'neutral', 'visible'] as const;
	const donts = ['makeup', 'filters', 'harsh_light', 'angle', 'close_up', 'cover'] as const;
</script>

<section class="flex flex-col gap-3" aria-label={t('onboarding.s7.rules_title')}>
	<div class="rounded-[var(--radius-card)] bg-surface p-4">
		<h3 class="mb-2.5 flex items-center gap-2 text-[14px] font-semibold">
			<span class="grid size-5 place-items-center rounded-full bg-positive/15 text-positive"><Check size={13} strokeWidth={3} /></span>
			{t('onboarding.s7.do_title')}
		</h3>
		<ul class="flex flex-col gap-2">
			{#each dos as k (k)}
				<li class="flex gap-2.5 text-[13px] leading-snug">
					<Check size={15} strokeWidth={2.5} class="mt-0.5 shrink-0 text-positive" />
					<span><span class="font-medium text-text">{t(`onboarding.s7.do.${k}`)}</span> <span class="text-muted">{t(`onboarding.s7.do.${k}_why`)}</span></span>
				</li>
			{/each}
		</ul>
	</div>
	<div class="rounded-[var(--radius-card)] bg-surface p-4">
		<h3 class="mb-2.5 flex items-center gap-2 text-[14px] font-semibold">
			<span class="grid size-5 place-items-center rounded-full bg-negative/15 text-negative"><X size={13} strokeWidth={3} /></span>
			{t('onboarding.s7.dont_title')}
		</h3>
		<ul class="flex flex-col gap-2">
			{#each donts as k (k)}
				<li class="flex gap-2.5 text-[13px] leading-snug">
					<X size={15} strokeWidth={2.5} class="mt-0.5 shrink-0 text-negative" />
					<span><span class="font-medium text-text">{t(`onboarding.s7.dont.${k}`)}</span> <span class="text-muted">{t(`onboarding.s7.dont.${k}_why`)}</span></span>
				</li>
			{/each}
		</ul>
	</div>
	<p class="px-1 text-[12px] leading-relaxed text-subtle">{t('onboarding.s7.rules_note')}</p>
</section>
