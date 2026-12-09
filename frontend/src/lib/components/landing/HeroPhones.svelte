<script lang="ts">
	// Landing hero: three phone mockups with HTML/CSS screens of the app (face report, Food Lens, progress).
	// Decorative and non-interactive (inert); the group is described with one label. Placeholder data only.
	import { ChevronLeft, Flame, Sparkles } from '@lucide/svelte';
	import PhoneFrame from './PhoneFrame.svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import MacroBar from '#lib/components/charts/MacroBar.svelte';
	import { fmt, fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import type { Annotation } from '#lib/api/types.js';
	import { itemKcal, mealItems, mealPhoto, mealTotals } from './meal.js';
	import { faceScores, weightSeries } from './series.js';

	// ---- Face report ----
	// Normalized landmarks on static/landing/face-chad.webp (hairline, brow, nose base, chin).
	const thirds = [0.175, 0.31, 0.455, 0.63];
	const points = [
		[0.425, 0.355],
		[0.575, 0.355],
		[0.5, 0.44],
		[0.445, 0.52],
		[0.555, 0.52],
		[0.355, 0.52],
		[0.645, 0.52],
		[0.5, 0.63]
	];
	const scores: [string, number][] = [
		['landing.score_skin', 8.4],
		['landing.score_jawline', 8.9],
		['landing.score_symmetry', 8.6],
		['landing.ph_grooming', 8.2]
	];

	// ---- Food Lens ----
	const annotations = $derived<Annotation[]>(
		mealItems.map((i) => ({ id: i.id, kind: 'box', label: t(i.name), category: i.estimated ? 'estimated' : 'food', coords: i.box }))
	);
	const totals = mealTotals(mealItems);

	// ---- Progress ----
	const weight = weightSeries();
	const W = 248;
	const H = 112;
	const lo = Math.min(...weight.map((p) => p.lo ?? p.value ?? Infinity)) - 0.3;
	const hi = Math.max(...weight.map((p) => p.hi ?? p.value ?? -Infinity)) + 0.3;
	const x = (i: number) => (i / (weight.length - 1)) * W;
	const y = (v: number) => H - ((v - lo) / (hi - lo)) * H;
	const trendPath = weight.map((p, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(p.trend ?? 0).toFixed(1)}`).join('');
	const bandPath =
		weight.map((p, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(p.hi ?? 0).toFixed(1)}`).join('') +
		weight
			.map((p, i) => [i, p] as const)
			.reverse()
			.map(([i, p]) => `L${x(i).toFixed(1)},${y(p.lo ?? 0).toFixed(1)}`)
			.join('') +
		'Z';
	const last = weight[weight.length - 1].trend ?? 0;
	const change30 = last - (weight[weight.length - 31].trend ?? 0);
	const months = [0, 30, 60, 89].map((i) => ({ x: x(i), label: fmtDate(weight[i].date, { day: 'numeric', month: 'short' }) }));

	const SW = 112;
	const SH = 40;
	const sMin = Math.min(...faceScores) - 0.1;
	const sMax = Math.max(...faceScores) + 0.1;
	const sx = (i: number) => (i / (faceScores.length - 1)) * SW;
	const sy = (v: number) => SH - ((v - sMin) / (sMax - sMin)) * SH;
	// Calories for the last 7 days (today still in progress) against the daily target.
	const kcalTarget = 2350;
	const week = [2210, 2380, 2150, 2290, 2420, 2180, 1380].map((v, i) => ({ v, day: fmtDate(weight[weight.length - 7 + i].date, { weekday: 'narrow' }) }));
	const scorePath = faceScores.map((v, i) => `${i ? 'L' : 'M'}${sx(i).toFixed(1)},${sy(v).toFixed(1)}`).join('');
</script>

<div role="img" aria-label={t('landing.phones_label')} class="relative mx-auto flex items-center justify-center [perspective:2400px]">
	<div inert class="contents">
		<!-- Left: face report -->
		<div class="side rise hidden md:block" style:--rot="24deg" style:--delay="120ms" style:transform-origin="right center">
			<PhoneFrame>
				<div class="px-4">
					<div class="flex h-10 items-center justify-between">
						<p class="text-[17px] font-semibold tracking-[-0.01em]">{t('landing.ph_face_title')}</p>
						<span class="text-[11px] text-muted">{t('landing.ph_today')}</span>
					</div>
					<div class="relative overflow-hidden rounded-[18px]">
						<img src="/landing/face-chad.webp" alt="" width="248" height="248" class="block aspect-square w-full object-cover" loading="eager" />
						<svg viewBox="0 0 100 100" preserveAspectRatio="none" class="absolute inset-0 size-full" aria-hidden="true">
							<line x1="50" y1="14" x2="50" y2="67" stroke="white" stroke-opacity="0.35" stroke-dasharray="2 2" vector-effect="non-scaling-stroke" />
							{#each thirds as ty (ty)}
								<line x1="27" x2="73" y1={ty * 100} y2={ty * 100} stroke="var(--lm-trend)" stroke-width="1.5" stroke-dasharray="4 3" vector-effect="non-scaling-stroke" />
							{/each}
							{#each points as [px, py], i (i)}
								<circle cx={px * 100} cy={py * 100} r="0.9" fill="white" stroke="black" stroke-opacity="0.4" stroke-width="0.3" />
							{/each}
						</svg>
						<span class="num absolute bottom-2.5 left-2.5 rounded-full bg-black/70 px-2.5 py-1 text-[12px] font-semibold text-white backdrop-blur">8.1 · Gigachad</span>
						<span class="num absolute right-2.5 bottom-2.5 rounded-full bg-black/70 px-2.5 py-1 text-[11px] font-medium text-white/80 backdrop-blur">30 · 32 · 38%</span>
					</div>
					<div class="mt-3.5 flex items-end gap-5">
						<div>
							<p class="text-[11px] font-medium text-muted">{t('landing.score_overall')}</p>
							<p class="num text-[30px] leading-none font-semibold tracking-tight">8.1<span class="ml-0.5 text-[11px] font-medium tracking-normal text-muted">/10</span></p>
						</div>
						<div>
							<p class="text-[11px] font-medium text-muted">{t('landing.score_potential')}</p>
							<p class="num text-[20px] leading-none font-semibold tracking-tight text-muted">8.6</p>
						</div>
					</div>
					<dl class="mt-3 flex flex-col gap-2">
						{#each scores as [k, v] (k)}
							<div class="grid grid-cols-[66px_1fr_24px] items-center gap-2 text-[11.5px]">
								<dt class="truncate text-muted">{t(k)}</dt>
								<dd class="h-1.5 overflow-hidden rounded-full bg-surface-3"><div class="h-full rounded-full bg-trend" style:width="{v * 10}%"></div></dd>
								<dd class="num text-right font-semibold">{fmt(v, 1)}</dd>
							</div>
						{/each}
					</dl>
					<div class="mt-3 rounded-[16px] bg-surface p-3">
						<p class="flex items-center gap-1.5 text-[10.5px] font-medium text-muted"><Sparkles size={12} class="text-trend" />{t('landing.ph_next')}</p>
						<p class="mt-1 text-[12.5px] leading-snug font-medium">{t('landing.plan_task1')}</p>
					</div>
				</div>
			</PhoneFrame>
		</div>

		<!-- Center: Food Lens -->
		<div class="rise relative z-10">
			<PhoneFrame>
				<div class="px-4">
					<div class="flex h-10 items-center justify-between">
						<p class="flex items-center gap-1 text-[17px] font-semibold tracking-[-0.01em]"><ChevronLeft size={18} class="-ml-1 text-muted" />Food Lens</p>
						<span class="rounded-full bg-surface-2 px-2.5 py-1 text-[11px] font-medium">{t('landing.ph_lunch')}</span>
					</div>
					<VisionOverlay
						src={mealPhoto.src}
						width={mealPhoto.width}
						height={mealPhoto.height}
						alt=""
						{annotations}
						showPopover={false}
						labelFor={(a) => {
							const it = mealItems.find((i) => i.id === a.id);
							return it ? `${t(it.name)} · ${fmt(itemKcal(it))}` : a.label;
						}}
						rounded="rounded-[18px]"
					/>
					<div class="mt-3 rounded-[18px] bg-surface p-3.5">
						<div class="flex items-baseline justify-between">
							<p class="text-[11px] font-medium text-muted">{t('landing.lens_total')}</p>
							<p class="text-[11px] text-muted">{t('landing.lens_ready', { n: mealItems.length })}</p>
						</div>
						<p class="num mt-1 text-[30px] leading-none font-semibold tracking-tight">
							{fmt(totals.kcal)}<span class="ml-1 text-[11px] font-medium tracking-normal text-muted">{t('unit.kcal')}</span>
						</p>
						<MacroBar class="mt-2.5" protein={totals.p} carbs={totals.c} fat={totals.f} />
					</div>
					<div class="mt-3 flex min-h-11 items-center justify-center rounded-full bg-inverse text-[14px] font-semibold text-inverse-text">{t('landing.lens_save')}</div>
				</div>
			</PhoneFrame>
		</div>

		<!-- Right: progress -->
		<div class="side rise hidden md:block" style:--rot="-24deg" style:--delay="240ms" style:transform-origin="left center">
			<PhoneFrame>
				<div class="px-4">
					<div class="flex h-10 items-center justify-between">
						<p class="text-[17px] font-semibold tracking-[-0.01em]">{t('landing.ph_progress')}</p>
						<span class="rounded-full bg-surface-2 px-2.5 py-1 text-[11px] font-medium">3M</span>
					</div>
					<div class="rounded-[18px] bg-surface p-3.5">
						<p class="text-[11px] font-medium text-muted">{t('landing.trend_label')}</p>
						<div class="mt-1 flex items-baseline justify-between">
							<p class="num text-[30px] leading-none font-semibold tracking-tight">
								{fmt(last, 1)}<span class="ml-1 text-[11px] font-medium tracking-normal text-muted">{t('unit.kg')}</span>
							</p>
							<p class="num text-[11px] font-semibold text-positive">{fmt(change30, 1)} {t('unit.kg')}</p>
						</div>
						<svg viewBox="0 0 {W} {H + 16}" class="mt-3 block w-full overflow-visible" aria-hidden="true">
							{#each [0.25, 0.5, 0.75] as g (g)}
								<line x1="0" x2={W} y1={H * g} y2={H * g} stroke="var(--lm-border)" stroke-dasharray="2 3" />
							{/each}
							<path d={bandPath} fill="var(--lm-data)" fill-opacity="0.16" />
							{#each weight as p, i (p.date)}
								{#if i % 2 === 0}<circle cx={x(i)} cy={y(p.value ?? 0)} r="1.3" fill="var(--lm-muted)" fill-opacity="0.7" />{/if}
							{/each}
							<path d={trendPath} fill="none" stroke="var(--lm-data)" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
							<circle cx={x(weight.length - 1)} cy={y(last)} r="3.5" fill="var(--lm-data)" stroke="var(--lm-surface)" stroke-width="2" />
							{#each months as m, i (i)}
								<text x={m.x} y={H + 13} font-size="9" fill="var(--lm-muted)" text-anchor={i === 0 ? 'start' : i === months.length - 1 ? 'end' : 'middle'}>{m.label}</text>
							{/each}
						</svg>
					</div>
					<div class="mt-3 flex items-center justify-between gap-3 rounded-[18px] bg-surface p-3.5">
						<div>
							<p class="text-[11px] font-medium text-muted">{t('landing.ph_face_score')}</p>
							<p class="num mt-1 text-[22px] leading-none font-semibold tracking-tight">
								8.1<span class="ml-1.5 text-[11px] font-semibold tracking-normal text-positive">+0.6</span>
							</p>
							<p class="mt-1 text-[10.5px] text-muted">{t('landing.ph_weeks')}</p>
						</div>
						<svg viewBox="-4 -4 {SW + 8} {SH + 8}" width={SW} height={SH + 8} class="overflow-visible" aria-hidden="true">
							<path d={scorePath} fill="none" stroke="var(--lm-trend)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
							<circle cx={sx(faceScores.length - 1)} cy={sy(faceScores[faceScores.length - 1])} r="3" fill="var(--lm-trend)" />
						</svg>
					</div>
					<div class="mt-3 rounded-[18px] bg-surface p-3.5">
						<div class="flex items-baseline justify-between">
							<p class="text-[11px] font-medium text-muted">{t('landing.ph_week_kcal')}</p>
							<p class="num text-[10.5px] text-muted">{fmt(kcalTarget)} {t('unit.kcal')}</p>
						</div>
						<div class="relative mt-2.5 flex h-12 items-end gap-2">
							<div class="absolute inset-x-0 border-t border-dashed border-muted/50" style:bottom="{(kcalTarget / 2600) * 100}%"></div>
							{#each week as d, i (i)}
								<div class="flex-1 rounded-[4px] bg-energy {i === week.length - 1 ? 'opacity-45' : ''}" style:height="{(d.v / 2600) * 100}%"></div>
							{/each}
						</div>
						<div class="mt-1 flex gap-2">
							{#each week as d, i (i)}<span class="flex-1 text-center text-[9px] text-muted">{d.day}</span>{/each}
						</div>
					</div>
					<div class="mt-3 grid grid-cols-3 gap-2">
						<div class="rounded-[16px] bg-surface p-2.5">
							<Flame size={14} class="text-energy" />
							<p class="num mt-1.5 text-[16px] leading-none font-semibold">12</p>
							<p class="mt-1 truncate text-[10px] text-muted">{t('landing.ph_streak')}</p>
						</div>
						<div class="rounded-[16px] bg-surface p-2.5">
							<span class="block size-3.5 rounded-full border-[3px] border-protein"></span>
							<p class="num mt-1.5 text-[16px] leading-none font-semibold">138<span class="text-[10px] font-medium text-muted"> g</span></p>
							<p class="mt-1 truncate text-[10px] text-muted">{t('macro.protein')}</p>
						</div>
						<div class="rounded-[16px] bg-surface p-2.5">
							<span class="block size-3.5 rounded-[4px] bg-data"></span>
							<p class="num mt-1.5 text-[16px] leading-none font-semibold">14</p>
							<p class="mt-1 truncate text-[10px] text-muted">{t('landing.ph_workouts')}</p>
						</div>
					</div>
				</div>
			</PhoneFrame>
		</div>
	</div>
</div>

<style>
	.side {
		transform: rotateY(var(--rot)) scale(0.9);
		margin-inline: -44px;
	}
	@media (min-width: 1024px) {
		.side {
			margin-inline: -8px;
		}
	}
	.rise {
		animation: rise 1000ms cubic-bezier(0.22, 1, 0.36, 1) both;
		animation-delay: var(--delay, 0ms);
	}
	@keyframes rise {
		from {
			opacity: 0;
			translate: 0 48px;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.rise {
			animation: none;
		}
	}
</style>
