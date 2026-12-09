<script lang="ts">
	// Face photo rules shown before capturing: one list, each rule marked allowed (✓) or not allowed (✗).
	// Mirrors the backend quality gate (prompt face_quality).
	import { Check, X } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	const rules = [
		{ key: 'bare_face', ok: true },
		{ key: 'makeup', ok: false },
		{ key: 'filters', ok: false },
		{ key: 'light', ok: true },
		{ key: 'harsh_light', ok: false },
		{ key: 'eye_level', ok: true },
		{ key: 'angle', ok: false },
		{ key: 'close_up', ok: false },
		{ key: 'neutral', ok: true },
		{ key: 'visible', ok: true },
		{ key: 'cover', ok: false }
	] as const;
</script>

<ul class="flex flex-col divide-y divide-border rounded-[var(--radius-card)] bg-surface px-4" aria-label={t('onboarding.s7.rules_title')}>
	{#each rules as r (r.key)}
		<li class="flex items-center gap-3 py-2.5">
			<span
				class="grid size-5 shrink-0 place-items-center rounded-full {r.ok ? 'bg-positive/15 text-positive' : 'bg-negative/15 text-negative'}"
				aria-label={t(r.ok ? 'onboarding.s7.allowed' : 'onboarding.s7.not_allowed')}
				role="img"
			>
				{#if r.ok}<Check size={13} strokeWidth={3} />{:else}<X size={13} strokeWidth={3} />{/if}
			</span>
			<p class="min-w-0 text-[14px] leading-snug font-medium">{t(`onboarding.s7.rule.${r.key}`)}</p>
		</li>
	{/each}
</ul>
<p class="mt-3 px-1 text-[12px] leading-relaxed text-subtle">{t('onboarding.s7.rules_note')}</p>
