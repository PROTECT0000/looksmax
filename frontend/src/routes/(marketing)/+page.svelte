<script lang="ts">
	// Landing page: the only full-width, responsive page. Mocks use AI-generated photos and placeholder data.
	import { Check, CircleCheck, Flame, ShieldCheck, Sigma, Lock, Wrench } from '@lucide/svelte';
	import Logo from '#lib/components/brand/Logo.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import LanguagePicker from '#lib/components/brand/LanguagePicker.svelte';
	import TrendChart from '#lib/components/charts/TrendChart.svelte';
	import Ring from '#lib/components/charts/Ring.svelte';
	import FoodLensDemo from '#lib/components/landing/FoodLensDemo.svelte';
	import FaceDemo from '#lib/components/landing/FaceDemo.svelte';
	import HeroPhones from '#lib/components/landing/HeroPhones.svelte';
	import LandingFooter from '#lib/components/landing/LandingFooter.svelte';
	import { weightSeries } from '#lib/components/landing/series.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { prefersReducedMotion } from '#lib/util/haptics.js';

	// Placeholder weight series: 90 days, slow cut from ~78.6 kg with daily water noise.
	const weight = weightSeries();
	let range = $state<'1m' | '3m'>('3m');
	const change30 = (weight[89].trend ?? 0) - (weight[59].trend ?? 0);

	let approved = $state(false);
	let tasks = $state([
		{ key: 'landing.plan_task1', slot: 'am', done: true, xp: 10 },
		{ key: 'landing.plan_task2', slot: 'am', done: true, xp: 30 },
		{ key: 'landing.plan_task3', slot: 'pm', done: false, xp: 15 },
		{ key: 'landing.plan_task4', slot: 'pm', done: false, xp: 10 }
	]);

	const sets = [
		{ kg: 24, reps: 10, rpe: 7.5 },
		{ kg: 24, reps: 9, rpe: 8 },
		{ kg: 26, reps: 8, rpe: 8.5, pr: true }
	];

	const nav = [
		{ href: '#features', key: 'landing.nav_features' },
		{ href: '#food-lens', key: 'landing.nav_lens' },
		{ href: '#coach', key: 'landing.nav_coach' }
	];

	// Smooth in-page anchor scrolling on this page only, unless the user prefers reduced motion.
	$effect(() => {
		if (prefersReducedMotion()) return;
		const html = document.documentElement;
		html.style.scrollBehavior = 'smooth';
		return () => {
			html.style.scrollBehavior = '';
		};
	});
</script>

<svelte:head>
	<title>Looksmax: {t('landing.hero_title')}</title>
	<meta name="description" content={t('landing.hero_sub')} />
</svelte:head>

<div class="min-h-dvh bg-bg text-text [font-feature-settings:'cv11']">
	<header data-theme="dark" class="sticky top-0 z-30 border-b border-white/10 bg-black/85 text-white backdrop-blur-xl">
		<div class="mx-auto flex h-16 max-w-[1200px] items-center justify-between gap-3 px-5 md:px-8">
			<a href="/" aria-label="Looksmax"><Logo /></a>
			<nav class="hidden items-center gap-8 md:flex" aria-label={t('landing.nav_label')}>
				{#each nav as n (n.href)}
					<a href={n.href} class="text-[14px] font-medium text-white/65 transition-colors hover:text-white">{t(n.key)}</a>
				{/each}
			</nav>
			<div class="flex items-center gap-1 sm:gap-2">
				<LanguagePicker />
				<a href="/login" class="hidden min-h-11 items-center rounded-full px-4 text-sm font-semibold text-white/65 hover:text-white sm:inline-flex">
					{t('landing.nav_login')}
				</a>
				<Button href="/register" size="sm">{t('landing.cta')}</Button>
			</div>
		</div>
	</header>

	<main>
		<!-- Hero: a bold all-caps headline, one CTA and three phones showing real app screens. -->
		<section data-theme="dark" class="relative overflow-hidden bg-black text-white">
			<div class="mx-auto flex max-w-[1200px] flex-col items-center px-5 pt-16 text-center md:px-8 md:pt-24">
				<h1 class="text-[clamp(44px,9.5vw,132px)] leading-[0.88] font-black tracking-[-0.045em] text-balance uppercase">
					{t('landing.hero_headline')}
				</h1>
				<p class="mt-6 text-[13px] font-light tracking-[0.38em] text-white/70 uppercase sm:text-[15px]">{t('landing.hero_kicker')}</p>
				<a
					href="/register"
					class="mt-9 inline-flex min-h-13 items-center justify-center rounded-full bg-white px-8 text-[16px] font-semibold text-black transition-transform duration-150 hover:scale-[1.02] active:scale-[0.98]"
				>
					{t('landing.cta_free')}
				</a>
				<p class="mt-4 text-[13px] text-white/45">{t('landing.hero_note')}</p>
			</div>
			<div class="mt-14 pb-12 md:mt-20 md:pb-16">
				<HeroPhones />
			</div>
		</section>

		<!-- Food Lens: the working demo on the meal photo. -->
		<section id="food-lens" class="mx-auto grid max-w-[1200px] scroll-mt-20 items-center gap-12 px-5 py-20 md:px-8 lg:grid-cols-[1fr_minmax(0,520px)] lg:gap-16 lg:py-28" aria-labelledby="lens-title">
			<div class="max-w-[560px]">
				<p class="text-[13px] font-semibold tracking-[0.3em] text-muted uppercase">{t('landing.lens_eyebrow')}</p>
				<h2 id="lens-title" class="mt-4 text-[36px] leading-[1.02] font-semibold tracking-[-0.035em] text-balance sm:text-[52px]">{t('landing.lens_title')}</h2>
				<p class="mt-5 max-w-[52ch] text-[17px] leading-relaxed text-muted">{t('landing.lens_body')}</p>
			</div>
			<figure class="w-full">
				<FoodLensDemo />
				<figcaption class="mt-3 px-1 text-sm text-muted">{t('landing.lens_caption')}</figcaption>
			</figure>
		</section>

		<section id="features" class="mx-auto max-w-[1200px] scroll-mt-20 px-5 pb-24 md:px-8" aria-labelledby="features-title">
			<h2 id="features-title" class="mb-8 max-w-[18ch] text-[32px] leading-[1.05] font-semibold tracking-[-0.03em] sm:text-[44px]">
				{t('landing.features_title')}
			</h2>

			<div class="grid gap-4 md:grid-cols-12">
				<!-- Face report -->
				<article id="face" class="scroll-mt-20 overflow-hidden rounded-[28px] bg-surface p-6 md:col-span-7 md:p-8">
					<div class="grid gap-6 sm:grid-cols-[minmax(0,260px)_1fr] sm:items-center">
						<div class="mx-auto w-full max-w-[260px]"><FaceDemo /></div>
						<div>
							<h3 class="text-2xl leading-tight font-semibold tracking-[-0.02em]">{t('landing.face_title')}</h3>
							<p class="mt-2 text-[15px] leading-relaxed text-muted">{t('landing.face_body')}</p>
							<div class="mt-6 flex items-end gap-6">
								<div>
									<p class="text-[13px] font-medium text-muted">{t('landing.score_overall')}</p>
									<p class="num mt-1 text-[44px] leading-none font-semibold tracking-tight">
										8.1<span class="ml-1 text-[13px] font-medium tracking-normal text-muted">/10</span>
									</p>
								</div>
								<div>
									<p class="text-[13px] font-medium text-muted">{t('landing.score_potential')}</p>
									<p class="num mt-1 text-[28px] leading-none font-semibold tracking-tight text-muted">8.6</p>
								</div>
							</div>
							<dl class="mt-5 flex flex-col gap-2.5">
								{#each [['landing.score_skin', 8.4], ['landing.score_jawline', 8.9], ['landing.score_symmetry', 8.6]] as [k, v] (k)}
									<div class="grid grid-cols-[88px_1fr_32px] items-center gap-3 text-[13px]">
										<dt class="text-muted">{t(k as string)}</dt>
										<dd class="h-1.5 overflow-hidden rounded-full bg-surface-3">
											<div class="h-full rounded-full bg-trend" style:width="{(v as number) * 10}%"></div>
										</dd>
										<dd class="num text-right font-semibold">{fmt(v as number, 1)}</dd>
									</div>
								{/each}
							</dl>
						</div>
					</div>
				</article>

				<!-- Coach -->
				<article id="coach" class="scroll-mt-20 flex flex-col rounded-[28px] bg-surface p-6 md:col-span-5 md:p-8">
					<h3 class="text-2xl leading-tight font-semibold tracking-[-0.02em]">{t('landing.coach_title')}</h3>
					<p class="mt-2 text-[15px] leading-relaxed text-muted">{t('landing.coach_body')}</p>
					<div class="mt-6 flex flex-1 flex-col justify-end gap-3 text-[14px] leading-relaxed">
						<p class="ml-auto max-w-[85%] rounded-[20px] rounded-br-md bg-inverse px-4 py-2.5 text-inverse-text">{t('landing.coach_user')}</p>
						<span class="inline-flex w-fit items-center gap-1.5 rounded-full bg-surface-2 px-3 py-1.5 text-xs text-muted">
							<CircleCheck size={14} class="text-positive" />{t('landing.coach_tool')}
						</span>
						<p class="max-w-[92%] rounded-[20px] rounded-bl-md bg-surface-2 px-4 py-2.5">{t('landing.coach_reply')}</p>
						<div class="rounded-[20px] p-4 ring-1 ring-border ring-inset">
							<p class="flex items-start gap-2 font-medium"><Wrench size={16} class="mt-1 shrink-0 text-muted" />{t('landing.coach_action')}</p>
							{#if approved}
								<p class="mt-3 flex items-center gap-1.5 text-sm text-muted"><Check size={16} class="text-positive" />{t('landing.coach_approved')}</p>
							{:else}
								<div class="mt-3 flex gap-2">
									<Button size="sm" onclick={() => (approved = true)}>{t('landing.coach_approve')}</Button>
									<Button size="sm" variant="secondary" onclick={() => (approved = true)}>{t('landing.coach_reject')}</Button>
								</div>
							{/if}
						</div>
					</div>
				</article>

				<!-- Weight trend -->
				<article class="rounded-[28px] bg-surface p-6 md:col-span-4">
					<h3 class="text-xl leading-tight font-semibold tracking-[-0.02em]">{t('landing.trend_title')}</h3>
					<p class="mt-2 text-sm leading-relaxed text-muted">{t('landing.trend_body')}</p>
					<div class="mt-5 flex items-baseline justify-between">
						<p class="num text-[32px] leading-none font-semibold tracking-tight">
							{fmt(weight[89].trend ?? 0, 1)}<span class="ml-1 text-[13px] font-medium tracking-normal text-muted">{t('unit.kg')}</span>
						</p>
						<p class="num text-[13px] text-muted">
							<span class="font-semibold text-positive">{fmt(change30, 1)} {t('unit.kg')}</span>
							{t('landing.trend_change')}
						</p>
					</div>
					<TrendChart class="mt-4" points={weight} label={t('landing.trend_label')} unit={t('unit.kg')} height={170} ranges={['1m', '3m']} bind:range />
				</article>

				<!-- Workout logger -->
				<article id="workout" class="scroll-mt-20 rounded-[28px] bg-surface p-6 md:col-span-4">
					<h3 class="text-xl leading-tight font-semibold tracking-[-0.02em]">{t('landing.workout_title')}</h3>
					<p class="mt-2 text-sm leading-relaxed text-muted">{t('landing.workout_body')}</p>
					<div class="mt-5 rounded-[20px] bg-surface-2 p-4">
						<div class="flex items-start justify-between gap-3">
							<div>
								<p class="font-semibold">{t('landing.workout_exercise')}</p>
								<p class="mt-0.5 text-xs text-muted">{t('landing.workout_target')}</p>
							</div>
							<Ring value={62} max={90} size={52} stroke={5} color="var(--lm-data)" label={t('landing.workout_rest')}>
								{#snippet center()}<span class="num text-[11px] font-semibold">1:28</span>{/snippet}
							</Ring>
						</div>
						<ol class="mt-3 flex flex-col divide-y divide-border">
							{#each sets as s, i (i)}
								<li class="num grid grid-cols-[56px_1fr_auto] items-center py-2 text-sm">
									<span class="text-muted">{t('landing.workout_set', { n: i + 1 })}</span>
									<span>
										<span class="font-semibold">{s.kg}</span><span class="text-muted"> kg × </span><span class="font-semibold">{s.reps}</span>
										<span class="ml-1 text-xs text-muted">@{s.rpe}</span>
									</span>
									{#if s.pr}
										<span class="inline-flex items-center gap-1 rounded-full bg-[color-mix(in_oklab,var(--lm-fat)_18%,transparent)] px-2 py-0.5 text-xs font-medium">
											<Flame size={12} class="text-fat" />{t('landing.workout_pr')}
										</span>
									{/if}
								</li>
							{/each}
						</ol>
					</div>
				</article>

				<!-- Daily plan -->
				<article id="plan" class="scroll-mt-20 rounded-[28px] bg-surface p-6 md:col-span-4">
					<h3 class="text-xl leading-tight font-semibold tracking-[-0.02em]">{t('landing.plan_title')}</h3>
					<p class="mt-2 text-sm leading-relaxed text-muted">{t('landing.plan_body')}</p>
					<div class="mt-5 flex items-center gap-2 text-[13px] font-medium">
						<Flame size={16} class="text-energy" />{t('landing.plan_streak')}
					</div>
					{#each ['am', 'pm'] as slot (slot)}
						<p class="mt-4 mb-1 text-[13px] font-medium text-muted">{t(slot === 'am' ? 'landing.plan_am' : 'landing.plan_pm')}</p>
						<ul class="flex flex-col">
							{#each tasks.filter((x) => x.slot === slot) as task (task.key)}
								<li>
									<button
										type="button"
										class="flex min-h-11 w-full items-center gap-3 text-left text-[15px]"
										aria-pressed={task.done}
										onclick={() => (task.done = !task.done)}
									>
										<span
											class="grid size-6 shrink-0 place-items-center rounded-full transition-colors {task.done ? 'bg-inverse text-inverse-text' : 'ring-2 ring-surface-3 ring-inset'}"
										>
											{#if task.done}<Check size={14} strokeWidth={3} class="animate-pop" />{/if}
										</span>
										<span class="flex-1 {task.done ? 'text-muted line-through decoration-subtle' : ''}">{t(task.key)}</span>
										<span class="num text-xs text-subtle">+{task.xp}</span>
									</button>
								</li>
							{/each}
						</ul>
					{/each}
				</article>
			</div>
		</section>

		<section id="safety" class="scroll-mt-16 border-y border-border/70 bg-surface/40" aria-labelledby="safety-title">
			<div class="mx-auto grid max-w-[1200px] gap-10 px-5 py-16 md:grid-cols-[260px_1fr] md:px-8">
				<h2 id="safety-title" class="text-[28px] leading-tight font-semibold tracking-[-0.03em]">{t('landing.safety_title')}</h2>
				<div class="grid gap-8 sm:grid-cols-3">
					{#each [{ i: ShieldCheck, n: 1 }, { i: Sigma, n: 2 }, { i: Lock, n: 3 }] as item (item.n)}
						{@const Icon = item.i}
						<div>
							<Icon size={22} class="text-muted" />
							<h3 class="mt-3 text-[17px] font-semibold">{t(`landing.safety_${item.n}_title`)}</h3>
							<p class="mt-1.5 text-[15px] leading-relaxed text-muted">{t(`landing.safety_${item.n}`)}</p>
						</div>
					{/each}
				</div>
			</div>
		</section>

		<section id="start" class="mx-auto max-w-[1200px] scroll-mt-16 px-5 py-24 md:px-8">
			<div class="max-w-[640px]">
				<h2 class="text-[36px] leading-[1.02] font-semibold tracking-[-0.035em] sm:text-[52px]">{t('landing.final_title')}</h2>
				<p class="mt-4 text-[17px] leading-relaxed text-muted">{t('landing.final_body')}</p>
				<Button href="/register" size="lg" class="mt-8">{t('landing.cta')}</Button>
			</div>
		</section>
	</main>

	<LandingFooter />
</div>
