<script lang="ts">
	// Step 3: goals, time, budget; training profile + PAR-Q screening when "body" is a focus.
	import { untrack } from 'svelte';
	import { HeartPulse } from '@lucide/svelte';
	import StepFrame from './StepFrame.svelte';
	import Section from './Section.svelte';
	import TagInput from './TagInput.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import Radio from '#lib/components/ui/Radio.svelte';
	import Stepper from '#lib/components/ui/Stepper.svelte';
	import Toggle from '#lib/components/ui/Toggle.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Equipment, FocusArea, ParQ } from '#lib/api/types.js';
	import { arr, boolOr, numOr, pick, saveError, saveStep, str, type OnNext } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	const focusOptions: FocusArea[] = ['face', 'skin', 'hair', 'body', 'nutrition'];
	const goalPresets = ['look_sharper', 'clear_skin', 'lose_fat', 'build_muscle', 'better_hair', 'overall_glow_up'];
	const equipmentOptions: Equipment[] = ['gym', 'dumbbells', 'barbell', 'kettlebell', 'bands', 'pullup_bar', 'bench', 'none'];
	const parqKeys: (keyof ParQ)[] = ['chest_pain', 'dizziness', 'heart_condition', 'joint_problem', 'blood_pressure_medication', 'other_reason'];

	let focus = $state<FocusArea[]>(arr<FocusArea>(pick(d, 'focus_areas')));
	const savedGoal = str(pick(d, 'primary_goal'), '');
	let goalPreset = $state<string | null>(goalPresets.includes(savedGoal) ? savedGoal : savedGoal ? 'custom' : null);
	let goalCustom = $state(goalPresets.includes(savedGoal) ? '' : savedGoal);
	let minutes = $state<number | null>(numOr(pick(d, 'daily_minutes'), 20));
	let budget = $state<'low' | 'mid' | 'high'>(str(pick(d, 'budget_tier'), 'mid'));

	let level = $state<'beginner' | 'intermediate' | 'advanced'>(str(pick(d, 'fitness.level'), 'beginner'));
	let days = $state(numOr(pick(d, 'fitness.days_per_week'), 3));
	let sessionMinutes = $state<number | null>(numOr(pick(d, 'fitness.session_minutes'), 45));
	let equipment = $state<Equipment[]>(arr<Equipment>(pick(d, 'fitness.equipment')));
	let injuries = $state<string[]>(arr<string>(pick(d, 'fitness.injuries')));
	let parq = $state<ParQ>(
		Object.fromEntries(parqKeys.map((k) => [k, boolOr(pick(d, `fitness.parq.${k}`), false)])) as unknown as ParQ
	);

	let loading = $state(false);
	let error = $state('');

	const body = $derived(focus.includes('body'));
	const anyParq = $derived(parqKeys.some((k) => parq[k]));
	const goal = $derived(goalPreset === 'custom' ? goalCustom.trim() : (goalPreset ?? ''));
	const valid = $derived(focus.length > 0 && goal.length > 0 && !!minutes && (!body || equipment.length > 0));

	async function submit() {
		loading = true;
		error = '';
		try {
			const payload: Record<string, unknown> = {
				focus_areas: focus,
				primary_goal: goal,
				daily_minutes: minutes,
				budget_tier: budget
			};
			if (body) {
				payload.fitness = {
					level,
					days_per_week: days,
					session_minutes: sessionMinutes,
					equipment,
					injuries,
					parq: { ...parq }
				};
			}
			onnext(await saveStep(3, payload));
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

<StepFrame step={3} title={t('onboarding.s3.title')} subtitle={t('onboarding.s3.subtitle')} canContinue={valid} {loading} {error} onContinue={submit}>
	<Section label={t('onboarding.s3.focus')} hint={t('onboarding.s3.focus_hint')}>
		<ChoiceChips multiple label={t('onboarding.s3.focus')} options={focusOptions.map((f) => ({ value: f, label: t(`onboarding.focus.${f}`) }))} bind:values={focus} />
	</Section>

	<Section label={t('onboarding.s3.goal')}>
		<ChoiceChips
			label={t('onboarding.s3.goal')}
			options={[...goalPresets.map((g) => ({ value: g, label: t(`onboarding.goal.${g}`) })), { value: 'custom', label: t('onboarding.goal.custom') }]}
			bind:value={goalPreset}
		/>
		{#if goalPreset === 'custom'}
			<input class="field" maxlength="140" placeholder={t('onboarding.s3.goal_placeholder')} aria-label={t('onboarding.s3.goal')} bind:value={goalCustom} />
		{/if}
	</Section>

	<Section label={t('onboarding.s3.minutes')} hint={t('onboarding.s3.minutes_hint')}>
		<ChoiceChips label={t('onboarding.s3.minutes')} options={[10, 20, 45, 60].map((m) => ({ value: m, label: `${m} ${t('unit.min')}` }))} bind:value={minutes} />
	</Section>

	<Section label={t('onboarding.s3.budget')}>
		<ListGroup>
			<div role="radiogroup" aria-label={t('onboarding.s3.budget')} class="divide-y divide-border">
				{#each ['low', 'mid', 'high'] as const as b (b)}
					<Radio checked={budget === b} label={t(`onboarding.budget.${b}`)} description={t(`onboarding.budget.${b}_desc`)} onselect={() => (budget = b)} />
				{/each}
			</div>
		</ListGroup>
	</Section>

	{#if body}
		<div class="flex flex-col gap-6 border-t border-border pt-6">
			<div>
				<h2 class="text-xl font-semibold tracking-tight">{t('onboarding.s3.training')}</h2>
				<p class="mt-1 text-[13px] text-muted">{t('onboarding.s3.training_hint')}</p>
			</div>

			<Section label={t('onboarding.s3.level')}>
				<ChoiceChips
					label={t('onboarding.s3.level')}
					options={(['beginner', 'intermediate', 'advanced'] as const).map((l) => ({ value: l, label: t(`onboarding.level.${l}`) }))}
					bind:value={level}
				/>
			</Section>

			<Card class="flex flex-col gap-3">
				<span class="text-[13px] font-medium text-muted">{t('onboarding.s3.days')}</span>
				<Stepper bind:value={days} min={2} max={6} unit={t('onboarding.s3.days_unit')} label={t('onboarding.s3.days')} />
			</Card>

			<Section label={t('onboarding.s3.session')}>
				<ChoiceChips label={t('onboarding.s3.session')} options={[30, 45, 60, 75, 90].map((m) => ({ value: m, label: `${m} ${t('unit.min')}` }))} bind:value={sessionMinutes} />
			</Section>

			<Section label={t('onboarding.s3.equipment')} hint={t('onboarding.s3.equipment_hint')}>
				<ChoiceChips
					multiple
					size="sm"
					label={t('onboarding.s3.equipment')}
					options={equipmentOptions.map((e) => ({ value: e, label: t(`onboarding.equipment.${e}`) }))}
					bind:values={equipment}
				/>
			</Section>

			<Section label={t('onboarding.s3.injuries')} hint={t('onboarding.s3.injuries_hint')}>
				<TagInput bind:values={injuries} label={t('onboarding.s3.injuries')} placeholder={t('onboarding.s3.injuries_placeholder')} />
			</Section>

			<Section label={t('onboarding.s3.parq')} hint={t('onboarding.s3.parq_hint')}>
				<ListGroup>
					{#each parqKeys as k (k)}
						<label class="flex min-h-14 items-center gap-3 px-4 py-3">
							<span class="flex-1 text-[15px] leading-snug">{t(`onboarding.parq.${k}`)}</span>
							<Toggle bind:checked={parq[k]} label={t(`onboarding.parq.${k}`)} />
						</label>
					{/each}
				</ListGroup>
				{#if anyParq}
					<div class="flex gap-3 rounded-[20px] bg-surface-2 p-4" role="note">
						<HeartPulse size={20} class="mt-0.5 shrink-0 text-warning" />
						<p class="text-[13px] leading-relaxed">{t('onboarding.s3.parq_notice')}</p>
					</div>
				{/if}
			</Section>
		</div>
	{/if}
</StepFrame>
