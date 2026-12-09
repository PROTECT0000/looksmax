<script lang="ts">
	// Step 6: lifestyle and diet.
	import { untrack } from 'svelte';
	import StepFrame from './StepFrame.svelte';
	import Section from './Section.svelte';
	import TagInput from './TagInput.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import Stepper from '#lib/components/ui/Stepper.svelte';
	import Toggle from '#lib/components/ui/Toggle.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { arr, boolOr, numOr, pick, saveError, saveStep, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	let sleep = $state(numOr(pick(d, 'lifestyle.sleep_hours', 'sleep_hours'), 7));
	let water = $state(numOr(pick(d, 'lifestyle.water_liters', 'water_liters'), 1.5));
	let smoking = $state(boolOr(pick(d, 'lifestyle.smoking', 'smoking'), false));
	let halal = $state(boolOr(pick(d, 'lifestyle.diet.halal', 'diet.halal'), true));
	let vegetarian = $state(boolOr(pick(d, 'lifestyle.diet.vegetarian', 'diet.vegetarian'), false));
	let allergies = $state<string[]>(arr<string>(pick(d, 'lifestyle.diet.allergies', 'diet.allergies')));
	let loading = $state(false);
	let error = $state('');

	async function submit() {
		loading = true;
		error = '';
		try {
			onnext(await saveStep(6, { sleep_hours: sleep, water_liters: water, smoking, diet: { halal, vegetarian, allergies } }));
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

<StepFrame step={6} title={t('onboarding.s6.title')} subtitle={t('onboarding.s6.subtitle')} {loading} {error} onContinue={submit}>
	<Card class="flex flex-col gap-3">
		<span class="text-[13px] font-medium text-muted">{t('onboarding.s6.sleep')}</span>
		<Stepper bind:value={sleep} min={3} max={12} step={0.5} digits={1} unit={t('onboarding.s6.hours_per_night')} label={t('onboarding.s6.sleep')} />
	</Card>
	<Card class="flex flex-col gap-3">
		<span class="text-[13px] font-medium text-muted">{t('onboarding.s6.water')}</span>
		<Stepper bind:value={water} min={0} max={6} step={0.25} digits={2} unit={t('onboarding.s6.liters_per_day')} label={t('onboarding.s6.water')} />
	</Card>

	<ListGroup>
		<label class="flex min-h-14 items-center gap-3 px-4 py-3">
			<span class="flex-1 text-[15px]">{t('onboarding.s6.smoking')}</span>
			<Toggle bind:checked={smoking} label={t('onboarding.s6.smoking')} />
		</label>
	</ListGroup>

	<Section label={t('onboarding.s6.diet')}>
		<ListGroup>
			<label class="flex min-h-14 items-center gap-3 px-4 py-3">
				<span class="flex-1 text-[15px]">{t('onboarding.s6.halal')}</span>
				<Toggle bind:checked={halal} label={t('onboarding.s6.halal')} />
			</label>
			<label class="flex min-h-14 items-center gap-3 px-4 py-3">
				<span class="flex-1 text-[15px]">{t('onboarding.s6.vegetarian')}</span>
				<Toggle bind:checked={vegetarian} label={t('onboarding.s6.vegetarian')} />
			</label>
		</ListGroup>
	</Section>

	<Section label={t('onboarding.s6.allergies')} hint={t('onboarding.s6.allergies_hint')}>
		<TagInput bind:values={allergies} label={t('onboarding.s6.allergies')} placeholder={t('onboarding.s6.allergies_placeholder')} />
	</Section>
</StepFrame>
