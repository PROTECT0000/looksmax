<script lang="ts">
	// Macros. variant "split": one segmented bar of energy share (P/F/C) with a legend.
	// variant "targets": three rows of consumed vs target with thin meters.
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';

	let {
		protein,
		fat,
		carbs,
		targets,
		variant = 'split',
		class: cls = ''
	}: {
		protein: number;
		fat: number;
		carbs: number;
		targets?: { protein: number; fat: number; carbs: number };
		variant?: 'split' | 'targets';
		class?: string;
	} = $props();

	const rows = $derived([
		{ key: 'protein', name: t('macro.protein'), g: protein, kcal: protein * 4, color: 'var(--lm-protein)', target: targets?.protein },
		{ key: 'fat', name: t('macro.fat'), g: fat, kcal: fat * 9, color: 'var(--lm-fat)', target: targets?.fat },
		{ key: 'carbs', name: t('macro.carbs'), g: carbs, kcal: carbs * 4, color: 'var(--lm-carbs)', target: targets?.carbs }
	]);
	const total = $derived(rows.reduce((a, r) => a + r.kcal, 0));
	const summary = $derived(t('chart.macro_summary', { p: fmt(protein), f: fmt(fat), c: fmt(carbs) }));
</script>

{#if variant === 'split'}
	<div class={cls}>
		<div class="flex h-2 w-full gap-0.5 overflow-hidden rounded-full" role="img" aria-label={summary}>
			{#if total > 0}
				{#each rows as r (r.key)}
					{#if r.kcal > 0}
						<div class="h-full rounded-full" style:background={r.color} style:flex-grow={r.kcal} title="{r.name} {fmt(r.g)} g"></div>
					{/if}
				{/each}
			{:else}
				<div class="h-full w-full rounded-full bg-surface-3"></div>
			{/if}
		</div>
		<div class="mt-3 grid grid-cols-3 gap-2">
			{#each rows as r (r.key)}
				<div class="flex flex-col">
					<span class="flex items-center gap-1.5 text-xs font-medium text-muted">
						<span class="size-2 rounded-full" style:background={r.color} aria-hidden="true"></span>{r.name}
					</span>
					<span class="num mt-0.5 text-[15px] font-semibold">
						{fmt(r.g)}<span class="ml-0.5 text-xs font-medium text-muted">g</span>
						<span class="ml-1 text-xs font-medium text-muted">{total > 0 ? fmt((r.kcal / total) * 100) : 0}%</span>
					</span>
				</div>
			{/each}
		</div>
	</div>
{:else}
	<div class="flex flex-col gap-3 {cls}" role="group" aria-label={summary}>
		{#each rows as r (r.key)}
			{@const ratio = r.target ? r.g / r.target : 0}
			<div>
				<div class="flex items-baseline justify-between text-[13px]">
					<span class="flex items-center gap-1.5 font-medium">
						<span class="size-2 rounded-full" style:background={r.color} aria-hidden="true"></span>{r.name}
					</span>
					<span class="num text-muted">
						<span class="font-semibold text-text">{fmt(r.g)}</span>{#if r.target}{' / '}{fmt(r.target)}{/if} g
					</span>
				</div>
				<div class="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
					<div
						class="h-full rounded-full transition-[width] duration-500 ease-[var(--ease-out-quint)]"
						style:width="{Math.min(1, ratio) * 100}%"
						style:background={r.color}
					></div>
				</div>
			</div>
		{/each}
	</div>
{/if}
