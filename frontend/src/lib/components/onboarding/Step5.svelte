<script lang="ts">
	// Step 5: hair profile.
	import { untrack } from 'svelte';
	import StepFrame from './StepFrame.svelte';
	import Section from './Section.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { arr, pick, saveError, saveStep, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	type Texture = 'straight' | 'wavy' | 'curly' | 'coily';
	type Length = 'buzz' | 'short' | 'medium' | 'long';
	type Density = 'thin' | 'medium' | 'thick';
	let texture = $state<Texture | null>((pick(d, 'hair.texture', 'texture') as Texture) ?? null);
	let length = $state<Length | null>((pick(d, 'hair.length', 'length') as Length) ?? null);
	let density = $state<Density | null>((pick(d, 'hair.density', 'density') as Density) ?? null);
	let concerns = $state<string[]>(arr<string>(pick(d, 'hair.concerns')));
	let loading = $state(false);
	let error = $state('');

	const valid = $derived(!!texture && !!length && !!density);

	async function submit() {
		loading = true;
		error = '';
		try {
			onnext(await saveStep(5, { texture, length, density, concerns }));
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

<StepFrame step={5} title={t('onboarding.s5.title')} subtitle={t('onboarding.s5.subtitle')} canContinue={valid} {loading} {error} onContinue={submit}>
	<Section label={t('onboarding.s5.texture')}>
		<ChoiceChips
			label={t('onboarding.s5.texture')}
			options={(['straight', 'wavy', 'curly', 'coily'] as const).map((v) => ({ value: v, label: t(`onboarding.texture.${v}`) }))}
			bind:value={texture}
		/>
	</Section>
	<Section label={t('onboarding.s5.length')}>
		<ChoiceChips
			label={t('onboarding.s5.length')}
			options={(['buzz', 'short', 'medium', 'long'] as const).map((v) => ({ value: v, label: t(`onboarding.length.${v}`) }))}
			bind:value={length}
		/>
	</Section>
	<Section label={t('onboarding.s5.density')} hint={t('onboarding.s5.density_hint')}>
		<ChoiceChips
			label={t('onboarding.s5.density')}
			options={(['thin', 'medium', 'thick'] as const).map((v) => ({ value: v, label: t(`onboarding.density.${v}`) }))}
			bind:value={density}
		/>
	</Section>
	<Section label={t('onboarding.s5.concerns')} hint={t('onboarding.s5.concerns_hint')}>
		<ChoiceChips
			multiple
			size="sm"
			label={t('onboarding.s5.concerns')}
			options={['thinning', 'receding', 'dandruff', 'frizz', 'oily_scalp', 'dry_scalp'].map((v) => ({ value: v, label: t(`onboarding.hair_concern.${v}`) }))}
			bind:values={concerns}
		/>
	</Section>
</StepFrame>
