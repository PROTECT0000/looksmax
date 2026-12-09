<script lang="ts">
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import { goto } from '$app/navigation';
	import { MessageCircle, Plus } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import ListRow from '#lib/components/ui/ListRow.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import type { Conversation } from '#lib/api/types.js';
	import { fmtRelative, t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	const list = resource(() => api.get<Conversation[]>('/coach/conversations'));
	$effect(() => {
		list.load();
	});

	let creating = $state(false);
	async function startChat(q?: string) {
		creating = true;
		try {
			const { id } = await api.post<{ id: string }>('/coach/conversations');
			await goto(q ? `/coach/${id}?q=${encodeURIComponent(q)}` : `/coach/${id}`);
		} catch {
			toast.error(t('common.error'));
		} finally {
			creating = false;
		}
	}

	const suggestions = ['coach.suggest.protein', 'coach.suggest.skin', 'coach.suggest.bench'];
	const sorted = $derived([...(list.data ?? [])].sort((a, b) => b.updated_at.localeCompare(a.updated_at)));
</script>

<Header profile title={t('coach.title')} subtitle={t('coach.subtitle')}>
	{#snippet actions()}
		<IconButton label={t('coach.new_chat')} variant="inverse" onclick={() => startChat()} disabled={creating}><Plus size={20} /></IconButton>
	{/snippet}
</Header>

<section class="mb-6 rounded-[var(--radius-card)] bg-surface p-4">
	<div class="flex items-center gap-2 text-[13px] font-medium text-muted"><AiSparkle size={15} tone="gradient" />{t('coach.ask_title')}</div>
	<div class="mt-3 flex flex-col gap-2">
		{#each suggestions as key (key)}
			<button
				type="button"
				class="min-h-12 rounded-2xl bg-surface-2 px-4 py-3 text-left text-[15px] leading-snug transition active:scale-[0.99] active:bg-surface-3 disabled:opacity-50"
				disabled={creating}
				onclick={() => startChat(t(key))}
			>
				{t(key)}
			</button>
		{/each}
	</div>
</section>

{#if list.initial}
	<div class="flex flex-col gap-2">
		{#each [0, 1, 2] as i (i)}<Skeleton class="h-16 w-full" rounded="rounded-2xl" />{/each}
	</div>
{:else if list.error}
	<ErrorState error={list.error} onretry={() => list.load()} />
{:else if sorted.length === 0}
	<EmptyState icon={MessageCircle} title={t('coach.empty_title')} body={t('coach.empty_body')}>
		{#snippet action()}
			<Button onclick={() => startChat()} loading={creating}>{t('coach.new_chat')}</Button>
		{/snippet}
	</EmptyState>
{:else}
	<ListGroup title={t('coach.recent')}>
		{#each sorted as c (c.id)}
			<ListRow href="/coach/{c.id}" title={c.title || t('coach.untitled')} subtitle={fmtRelative(c.updated_at)} />
		{/each}
	</ListGroup>
{/if}
