<script lang="ts">
	// Free-text chips (injuries, allergies): type and press Enter/comma to add; tap a chip to remove it.
	import { Plus, X } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { values = $bindable([]), placeholder, label }: { values?: string[]; placeholder: string; label: string } = $props();
	let draft = $state('');

	function add() {
		const v = draft.trim().replace(/,$/, '').trim();
		if (v && !values.some((x) => x.toLowerCase() === v.toLowerCase())) values = [...values, v];
		draft = '';
	}
</script>

<div class="flex flex-col gap-2">
	<div class="flex gap-2">
		<input
			class="field"
			aria-label={label}
			{placeholder}
			bind:value={draft}
			onkeydown={(e) => {
				if (e.key === 'Enter' || e.key === ',') {
					e.preventDefault();
					add();
				}
			}}
			onblur={() => draft.trim() && add()}
		/>
		<button
			type="button"
			class="grid size-12 shrink-0 place-items-center rounded-2xl bg-surface-2 active:bg-surface-3 disabled:opacity-40"
			aria-label={t('common.add')}
			disabled={!draft.trim()}
			onclick={add}><Plus size={20} /></button
		>
	</div>
	{#if values.length}
		<div class="flex flex-wrap gap-2">
			{#each values as v (v)}
				<button
					type="button"
					class="inline-flex min-h-9 items-center gap-1.5 rounded-full bg-surface-2 pr-2.5 pl-3.5 text-[13px] font-medium active:bg-surface-3"
					aria-label="{t('common.remove')} {v}"
					onclick={() => (values = values.filter((x) => x !== v))}
				>
					{v}<X size={14} class="text-muted" />
				</button>
			{/each}
		</div>
	{/if}
</div>
