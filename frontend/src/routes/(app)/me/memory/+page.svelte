<script lang="ts">
	import { Brain } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import type { Memory } from '#lib/api/types.js';
	import { fmtRelative, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	const list = resource(() => api.get<Memory[]>('/memories'));
	$effect(() => {
		list.load();
	});

	const order = ['goal', 'preference', 'constraint', 'insight', 'event'];
	const groups = $derived.by(() => {
		const map = new Map<string, Memory[]>();
		for (const m of list.data ?? []) map.set(m.kind, [...(map.get(m.kind) ?? []), m]);
		return [...map.entries()].sort((a, b) => (order.indexOf(a[0]) + 99) % 99 - ((order.indexOf(b[0]) + 99) % 99));
	});

	// Importance is shown on a 1–5 scale; the API may use 0..1.
	const toScale = (v: number) => (v > 0 && v <= 1 && !Number.isInteger(v) ? Math.max(1, Math.round(v * 5)) : Math.min(5, Math.max(1, Math.round(v))));

	let editing = $state<Memory | null>(null);
	let open = $state(false);
	let content = $state('');
	let importance = $state<number | null>(3);
	let saving = $state(false);
	let confirmDelete = $state(false);

	function edit(m: Memory) {
		editing = m;
		content = m.content;
		importance = toScale(m.importance);
		confirmDelete = false;
		open = true;
	}

	async function save() {
		if (!editing) return;
		saving = true;
		const fractional = editing.importance > 0 && editing.importance <= 1 && !Number.isInteger(editing.importance);
		const imp = importance ?? 3;
		try {
			await api.patch(`/memories/${editing.id}`, { content: content.trim(), importance: fractional ? imp / 5 : imp });
			open = false;
			toast.success(t('common.saved'));
			list.load();
		} catch {
			toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}

	async function remove() {
		if (!editing) return;
		if (!confirmDelete) {
			confirmDelete = true;
			return;
		}
		saving = true;
		try {
			await api.del(`/memories/${editing.id}`);
			open = false;
			toast.show(t('me.memory.forgotten'));
			list.load();
		} catch {
			toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}
</script>

<Header title={t('me.memory.title')} subtitle={t('me.memory.subtitle')} back="/me" />

{#if list.initial}
	<div class="flex flex-col gap-2">
		{#each [0, 1, 2, 3] as i (i)}<Skeleton class="h-16 w-full" rounded="rounded-2xl" />{/each}
	</div>
{:else if list.error}
	<ErrorState error={list.error} onretry={() => list.load()} />
{:else if !groups.length}
	<EmptyState icon={Brain} title={t('me.memory.empty_title')} body={t('me.memory.empty_body')} />
{:else}
	<div class="flex flex-col gap-5">
		{#each groups as [kind, items] (kind)}
			<ListGroup title={tOr(`me.memory.kind.${kind}`, kind)}>
				{#each items as m (m.id)}
					<button type="button" class="flex min-h-14 w-full flex-col gap-1 px-4 py-3 text-left active:bg-surface-2" onclick={() => edit(m)}>
						<span class="text-[15px] leading-snug">{m.content}</span>
						<span class="flex items-center gap-2 text-xs text-muted">
							<span class="flex gap-0.5" aria-label={t('me.memory.importance_value', { n: toScale(m.importance) })}>
								{#each [1, 2, 3, 4, 5] as d (d)}
									<span class="size-1.5 rounded-full {d <= toScale(m.importance) ? 'bg-text' : 'bg-surface-3'}"></span>
								{/each}
							</span>
							<span>{fmtRelative(m.created_at)}</span>
						</span>
					</button>
				{/each}
			</ListGroup>
		{/each}
	</div>
{/if}

<BottomSheet bind:open title={t('me.memory.edit')}>
	<div class="flex flex-col gap-4 pt-2">
		<FormField label={t('me.memory.content')} id="memory-content">
			<textarea id="memory-content" class="field" rows="4" bind:value={content}></textarea>
		</FormField>
		<FormField label={t('me.memory.importance')}>
			<ChoiceChips
				label={t('me.memory.importance')}
				options={[1, 2, 3, 4, 5].map((n) => ({ value: n, label: String(n) }))}
				bind:value={importance}
			/>
		</FormField>
		<Button block loading={saving && !confirmDelete} disabled={!content.trim()} onclick={save}>{t('common.save')}</Button>
		<Button block variant={confirmDelete ? 'danger' : 'ghost'} loading={saving && confirmDelete} onclick={remove}>
			{t(confirmDelete ? 'me.memory.confirm_forget' : 'me.memory.forget')}
		</Button>
	</div>
</BottomSheet>
