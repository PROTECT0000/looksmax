<script lang="ts">
	// Step 2: basics. Must be 18+.
	import { untrack } from 'svelte';
	import StepFrame from './StepFrame.svelte';
	import Section from './Section.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import Radio from '#lib/components/ui/Radio.svelte';
	import Stepper from '#lib/components/ui/Stepper.svelte';
	import DateField from '#lib/components/ui/DateField.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { ActivityLevel } from '#lib/api/types.js';
	import { ageOn, numOr, pick, saveError, saveStep, str, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	let sex = $state<'male' | 'female' | null>((pick(d, 'sex') as 'male' | 'female' | undefined) ?? null);
	let birth = $state(str(pick(d, 'birth_date'), ''));
	let height = $state(numOr(pick(d, 'height_cm'), 170));
	let weight = $state(numOr(pick(d, 'weight_kg'), 65));
	let activity = $state<ActivityLevel | null>((pick(d, 'activity_level') as ActivityLevel | undefined) ?? null);
	let loading = $state(false);
	let error = $state('');

	const levels: ActivityLevel[] = ['sedentary', 'light', 'moderate', 'active', 'very_active'];
	const age = $derived(birth ? ageOn(birth) : NaN);
	const birthError = $derived(birth && (Number.isNaN(age) || age < 18) ? t('onboarding.s2.under_18') : birth && age > 100 ? t('onboarding.s2.invalid_date') : '');
	const valid = $derived(!!sex && !!birth && !birthError && !!activity && height > 0 && weight > 0);
	const maxDate = (() => {
		const n = new Date();
		return `${n.getFullYear() - 18}-${String(n.getMonth() + 1).padStart(2, '0')}-${String(n.getDate()).padStart(2, '0')}`;
	})();

	async function submit() {
		loading = true;
		error = '';
		try {
			onnext(await saveStep(2, { sex, birth_date: birth, height_cm: height, weight_kg: weight, activity_level: activity }));
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

<StepFrame step={2} title={t('onboarding.s2.title')} subtitle={t('onboarding.s2.subtitle')} canContinue={valid} {loading} {error} onContinue={submit}>
	<Section label={t('onboarding.s2.sex')} hint={t('onboarding.s2.sex_hint')}>
		<ChoiceChips
			label={t('onboarding.s2.sex')}
			options={[
				{ value: 'male', label: t('onboarding.s2.male') },
				{ value: 'female', label: t('onboarding.s2.female') }
			]}
			bind:value={sex}
		/>
	</Section>

	<Section label={t('onboarding.s2.birth_date')}>
		<DateField label={t('onboarding.s2.birth_date')} bind:value={birth} min="1920-01-01" max={maxDate} fallback="2000-01-01" invalid={!!birthError} />
		{#if birthError}<p class="-mt-1 px-1 text-[13px] text-negative" role="alert">{birthError}</p>{/if}
	</Section>

	<div class="grid grid-cols-1 gap-3">
		<Card class="flex flex-col gap-3">
			<span class="text-[13px] font-medium text-muted">{t('onboarding.s2.height')}</span>
			<Stepper bind:value={height} min={120} max={230} step={1} unit={t('unit.cm')} label={t('onboarding.s2.height')} />
		</Card>
		<Card class="flex flex-col gap-3">
			<span class="text-[13px] font-medium text-muted">{t('onboarding.s2.weight')}</span>
			<Stepper bind:value={weight} min={30} max={250} step={0.5} digits={1} unit={t('unit.kg')} label={t('onboarding.s2.weight')} />
		</Card>
	</div>

	<Section label={t('onboarding.s2.activity')}>
		<ListGroup>
			<div role="radiogroup" aria-label={t('onboarding.s2.activity')} class="divide-y divide-border">
				{#each levels as l (l)}
					<Radio
						checked={activity === l}
						label={t(`onboarding.activity.${l}`)}
						description={t(`onboarding.activity.${l}_desc`)}
						onselect={() => (activity = l)}
					/>
				{/each}
			</div>
		</ListGroup>
	</Section>
</StepFrame>
