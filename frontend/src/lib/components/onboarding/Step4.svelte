<script lang="ts">
	// Step 4: skin quiz. Six one-tap questions (answers 1–4) + concerns. Shows the computed skin type after saving.
	import { untrack } from 'svelte';
	import { Check, Droplets } from '@lucide/svelte';
	import StepFrame from './StepFrame.svelte';
	import Section from './Section.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { haptic, prefersReducedMotion } from '#lib/util/haptics.js';
	import { arr, pick, saveError, saveStep, type OnNext, type StepResponse } from './util.js';

	let { data, onnext }: { data: Record<string, unknown>; onnext: OnNext } = $props();
	const d = untrack(() => data);

	const questions = ['shine_midday', 'tightness_after_wash', 'breakouts', 'sensitivity', 'flaking', 'pores'] as const;
	type Q = (typeof questions)[number];
	const concernOptions = ['acne', 'dark_spots', 'texture', 'redness', 'dullness', 'aging', 'dark_circles', 'oiliness', 'dryness'];

	const saved = (pick(d, 'skin.answers', 'answers') ?? {}) as Partial<Record<Q, number>>;
	let answers = $state<Partial<Record<Q, number>>>({ ...saved });
	let concerns = $state<string[]>(arr<string>(pick(d, 'skin.concerns', 'concerns')));
	let loading = $state(false);
	let error = $state('');
	let result = $state<StepResponse | null>(null);
	let cards: HTMLElement[] = $state([]);

	const answered = $derived(questions.filter((q) => answers[q]).length);
	const skinType = $derived(result ? (pick(result.data, 'skin.skin_type', 'skin_type') as string | undefined) : undefined);

	function answer(i: number, q: Q, v: number) {
		answers[q] = v;
		haptic(6);
		const next = questions.findIndex((qq, j) => j > i && !answers[qq]);
		if (next >= 0) cards[next]?.scrollIntoView({ behavior: prefersReducedMotion() ? 'auto' : 'smooth', block: 'center' });
	}

	async function submit() {
		if (result) {
			onnext(result);
			return;
		}
		loading = true;
		error = '';
		try {
			const res = await saveStep(4, { answers: { ...answers }, concerns });
			if (pick(res.data, 'skin.skin_type', 'skin_type')) {
				result = res;
				window.scrollTo({ top: 0, behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
			} else onnext(res);
		} catch (e) {
			error = saveError(e, t('common.error'));
		} finally {
			loading = false;
		}
	}
</script>

<StepFrame
	step={4}
	title={result ? t('onboarding.s4.result_title') : t('onboarding.s4.title')}
	subtitle={result ? undefined : t('onboarding.s4.subtitle')}
	canContinue={!!result || answered === questions.length}
	{loading}
	{error}
	onContinue={submit}
>
	{#if result && skinType}
		<div class="flex animate-fade-up flex-col items-center rounded-[var(--radius-card)] bg-surface px-6 py-10 text-center">
			<div class="grid size-16 place-items-center rounded-full bg-surface-2"><Droplets size={28} class="text-data" /></div>
			<p class="mt-5 text-[13px] font-medium text-muted">{t('onboarding.s4.your_type')}</p>
			<p class="mt-1 text-[34px] leading-tight font-semibold tracking-tight">{tOr(`onboarding.skin_type.${skinType}`, skinType)}</p>
			<p class="mt-3 max-w-[32ch] text-[15px] leading-relaxed text-muted">{tOr(`onboarding.skin_type.${skinType}_desc`, '')}</p>
		</div>
	{:else}
		<p class="num -mt-2 text-[13px] font-medium text-muted">{t('onboarding.s4.answered', { n: answered, total: questions.length })}</p>
		{#each questions as q, i (q)}
			<section bind:this={cards[i]} class="rounded-[var(--radius-card)] bg-surface p-4" aria-labelledby="q-{q}">
				<div class="flex items-start gap-3">
					<span class="num grid size-7 shrink-0 place-items-center rounded-full text-[13px] font-semibold {answers[q] ? 'bg-inverse text-inverse-text' : 'bg-surface-2 text-muted'}">
						{#if answers[q]}<Check size={14} strokeWidth={3} />{:else}{i + 1}{/if}
					</span>
					<h2 id="q-{q}" class="pt-0.5 text-[16px] leading-snug font-semibold">{t(`onboarding.quiz.${q}`)}</h2>
				</div>
				<div class="mt-3 grid grid-cols-2 gap-2" role="radiogroup" aria-labelledby="q-{q}">
					{#each [1, 2, 3, 4] as v (v)}
						<button
							type="button"
							role="radio"
							aria-checked={answers[q] === v}
							class="min-h-14 rounded-2xl px-3 py-2.5 text-left text-[14px] leading-snug font-medium transition-colors duration-150 {answers[q] === v
								? 'bg-inverse text-inverse-text'
								: 'bg-surface-2 active:bg-surface-3'}"
							onclick={() => answer(i, q, v)}
						>
							{t(`onboarding.quiz.${q}.${v}`)}
						</button>
					{/each}
				</div>
			</section>
		{/each}

		<Section label={t('onboarding.s4.concerns')} hint={t('onboarding.s4.concerns_hint')}>
			<ChoiceChips
				multiple
				size="sm"
				label={t('onboarding.s4.concerns')}
				options={concernOptions.map((c) => ({ value: c, label: t(`onboarding.concern.${c}`) }))}
				bind:values={concerns}
			/>
		</Section>
	{/if}
</StepFrame>
