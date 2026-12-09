<script lang="ts">
	// Step 1: language, 18+ confirmation, consents.
	import { untrack } from 'svelte';
	import { ShieldCheck } from '@lucide/svelte';
	import StepFrame from './StepFrame.svelte';
	import Section from './Section.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import Radio from '#lib/components/ui/Radio.svelte';
	import Toggle from '#lib/components/ui/Toggle.svelte';
	import { locale, setLocale, t } from '#lib/i18n/i18n.svelte.js';
	import type { Locale } from '#lib/api/types.js';
	import { boolOr, pick, saveError, saveStep, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	let lang = $state<Locale>(locale());
	let adult = $state(boolOr(pick(d, 'age_confirmed'), false));
	let disclaimer = $state(boolOr(pick(d, 'consents.disclaimer'), false));
	let photoStorage = $state(boolOr(pick(d, 'consents.photo_storage'), true));
	let loading = $state(false);
	let error = $state('');

	function chooseLang(l: Locale) {
		lang = l;
		setLocale(l);
	}

	async function submit() {
		loading = true;
		error = '';
		try {
			const res = await saveStep(1, { locale: lang, age_confirmed: true, consents: { disclaimer: true, photo_storage: photoStorage } });
			onnext(res);
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

<StepFrame step={1} title={t('onboarding.s1.title')} subtitle={t('onboarding.s1.subtitle')} canContinue={adult && disclaimer} {loading} {error} onContinue={submit}>
	<Section label={t('onboarding.s1.language')}>
		<ListGroup>
			<div role="radiogroup" aria-label={t('onboarding.s1.language')} class="divide-y divide-border">
				<Radio checked={lang === 'id'} label="Bahasa Indonesia" onselect={() => chooseLang('id')} />
				<Radio checked={lang === 'en'} label="English" onselect={() => chooseLang('en')} />
			</div>
		</ListGroup>
	</Section>

	<Section label={t('onboarding.s1.consent')}>
		<ListGroup>
			<label class="flex min-h-14 items-center gap-3 px-4 py-3">
				<span class="flex-1 text-[15px]">{t('onboarding.s1.adult')}</span>
				<Toggle bind:checked={adult} label={t('onboarding.s1.adult')} />
			</label>
			<label class="flex min-h-14 items-center gap-3 px-4 py-3">
				<span class="flex-1">
					<span class="block text-[15px]">{t('onboarding.s1.disclaimer')}</span>
					<span class="mt-0.5 block text-[13px] leading-snug text-muted">{t('onboarding.s1.disclaimer_body')}</span>
				</span>
				<Toggle bind:checked={disclaimer} label={t('onboarding.s1.disclaimer')} />
			</label>
			<label class="flex min-h-14 items-center gap-3 px-4 py-3">
				<span class="flex-1">
					<span class="block text-[15px]">{t('onboarding.s1.photo_storage')}</span>
					<span class="mt-0.5 block text-[13px] leading-snug text-muted">{t('onboarding.s1.photo_storage_body')}</span>
				</span>
				<Toggle bind:checked={photoStorage} label={t('onboarding.s1.photo_storage')} />
			</label>
		</ListGroup>
	</Section>

	<p class="flex gap-2 px-1 text-[13px] leading-relaxed text-muted">
		<ShieldCheck size={16} class="mt-0.5 shrink-0" />
		{t('onboarding.s1.privacy')}
	</p>
</StepFrame>
