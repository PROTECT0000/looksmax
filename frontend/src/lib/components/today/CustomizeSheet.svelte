<script lang="ts">
	// "Add or remove insights": hold-and-drag to reorder visible insights, toggles to show/hide. Emits the new layout on every change.
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import SortableList from '#lib/components/ui/SortableList.svelte';
	import Toggle from '#lib/components/ui/Toggle.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { InsightKey } from '#lib/api/types.js';

	const ALL_INSIGHTS: InsightKey[] = ['tasks', 'calories', 'macros', 'weight_trend', 'workouts_week', 'habit_grid', 'looks_score'];

	let {
		open = $bindable(false),
		layout,
		onchange
	}: { open?: boolean; layout: InsightKey[]; onchange: (layout: InsightKey[]) => void } = $props();

	const hidden = $derived(ALL_INSIGHTS.filter((k) => !layout.includes(k)));
	const name = (k: InsightKey) => t(`today.insight.${k}`);

	function toggle(key: InsightKey, on: boolean) {
		if (on) onchange([...layout, key]);
		else onchange(layout.filter((k) => k !== key));
	}
</script>

{#snippet info(k: InsightKey, on: boolean)}
	<div class="min-w-0 flex-1">
		<p class="text-[15px] font-medium {on ? '' : 'text-muted'}">{name(k)}</p>
		<p class="mt-0.5 truncate text-[13px] text-muted">{t(`today.insight.${k}_desc`)}</p>
	</div>
{/snippet}

<BottomSheet bind:open title={t('today.customize.title')} description={t('today.customize.subtitle')}>
	{#if layout.length > 1}
		<p class="mb-1 text-[12px] font-medium tracking-wide text-subtle uppercase">{t('common.reorder.visible_hint')}</p>
	{/if}
	<SortableList items={layout} key={(k) => k} label={name} onreorder={onchange} class="-mx-2" itemClass="min-h-16 pr-2">
		{#snippet row(k)}
			<div class="flex items-center gap-2 py-2">
				{@render info(k, true)}
				<Toggle checked label={name(k)} onchange={(v) => toggle(k, v)} />
			</div>
		{/snippet}
	</SortableList>

	{#if hidden.length}
		<ul class="mt-2 flex flex-col divide-y divide-border border-t border-border">
			{#each hidden as k (k)}
				<li class="flex min-h-16 items-center gap-2 py-2 pl-[44px]">
					{@render info(k, false)}
					<Toggle checked={false} label={name(k)} onchange={(v) => toggle(k, v)} />
				</li>
			{/each}
		</ul>
	{/if}
</BottomSheet>
