<script lang="ts">
	// Type ingredients as chips → POST /skincare/check-conflicts.
	import { X } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import ConflictList from './ConflictList.svelte';
	import { api } from '#lib/api/client.js';
	import type { Conflict } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { open = $bindable(false) }: { open?: boolean } = $props();
	let input = $state('');
	let items = $state<string[]>([]);
	let result = $state<Conflict[] | null>(null);
	let loading = $state(false);

	function add() {
		const parts = input
			.split(',')
			.map((s) => s.trim())
			.filter(Boolean)
			.filter((s) => !items.some((x) => x.toLowerCase() === s.toLowerCase()));
		items = [...items, ...parts];
		input = '';
		result = null;
	}
	async function check() {
		if (input.trim()) add();
		loading = true;
		try {
			const r = await api.post<{ conflicts: Conflict[] }>('/skincare/check-conflicts', { ingredients: items });
			result = r?.conflicts ?? [];
		} catch {
			toast.error(t('common.error'));
		} finally {
			loading = false;
		}
	}
	const examples = ['Retinol', 'Vitamin C', 'AHA', 'BHA', 'Niacinamide', 'Benzoyl peroxide'];
</script>

<BottomSheet bind:open title={t('me.skin.conflicts_title')} description={t('me.skin.conflicts_sub')}>
	<form
		class="flex gap-2 pt-1"
		onsubmit={(e) => {
			e.preventDefault();
			add();
		}}
	>
		<input class="field" placeholder={t('me.skin.ingredient_placeholder')} aria-label={t('me.skin.ingredient_placeholder')} bind:value={input} enterkeyhint="enter" />
		<Button type="submit" variant="secondary" disabled={!input.trim()}>{t('common.add')}</Button>
	</form>
	<div class="mt-3 flex flex-wrap gap-2">
		{#each items as it (it)}
			<span class="inline-flex min-h-9 items-center gap-1 rounded-full bg-surface-2 pr-1 pl-3 text-[13px] font-medium">
				{it}
				<button type="button" class="grid size-7 place-items-center rounded-full text-muted" aria-label="{t('common.remove')} {it}" onclick={() => ((items = items.filter((x) => x !== it)), (result = null))}><X size={13} /></button>
			</span>
		{/each}
		{#if !items.length}
			{#each examples as ex (ex)}
				<button type="button" class="min-h-9 rounded-full px-3 text-[13px] text-muted ring-1 ring-border ring-inset" onclick={() => (items = [...items, ex])}>+ {ex}</button>
			{/each}
		{/if}
	</div>
	<Button block class="mt-4" loading={loading} disabled={items.length + (input.trim() ? 1 : 0) < 2} onclick={check}>{t('me.skin.check')}</Button>
	{#if result}
		<div class="mt-5">
			<ConflictList conflicts={result} />
		</div>
	{/if}
</BottomSheet>
