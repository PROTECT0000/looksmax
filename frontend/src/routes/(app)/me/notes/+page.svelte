<script lang="ts">
	import { Lock, NotebookPen, Plus } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import type { Note } from '#lib/api/types.js';
	import { fmtRelative, t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	const list = resource(() => api.get<Note[]>('/notes'));
	$effect(() => {
		list.load();
	});

	let editing = $state<Note | null>(null);
	let open = $state(false);
	let title = $state('');
	let body = $state('');
	let saving = $state(false);
	let confirmDelete = $state(false);

	const canSave = $derived(!!(title.trim() || body.trim()));

	function compose(n: Note | null) {
		editing = n;
		title = n?.title ?? '';
		body = n?.body ?? '';
		confirmDelete = false;
		open = true;
	}

	async function save() {
		saving = true;
		const payload = { title: title.trim(), body: body.trim() };
		try {
			if (editing) await api.patch(`/notes/${editing.id}`, payload);
			else await api.post('/notes', payload);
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
			await api.del(`/notes/${editing.id}`);
			open = false;
			toast.show(t('common.deleted'));
			list.load();
		} catch {
			toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}
</script>

<Header title={t('me.notes.title')} subtitle={t('me.notes.subtitle')} back="/me">
	{#snippet actions()}
		<IconButton label={t('me.notes.new')} onclick={() => compose(null)}><Plus size={20} /></IconButton>
	{/snippet}
</Header>

{#if list.initial}
	<div class="flex flex-col gap-2">
		{#each [0, 1, 2] as i (i)}<Skeleton class="h-16 w-full" rounded="rounded-2xl" />{/each}
	</div>
{:else if list.error}
	<ErrorState error={list.error} onretry={() => list.load()} />
{:else if !list.data?.length}
	<EmptyState icon={NotebookPen} title={t('me.notes.empty_title')} body={t('me.notes.empty_body')} />
	<Button block class="mt-4" onclick={() => compose(null)}><Plus size={18} />{t('me.notes.new')}</Button>
{:else}
	<ListGroup>
		{#each list.data as n (n.id)}
			<button type="button" class="flex min-h-14 w-full flex-col gap-1 px-4 py-3 text-left active:bg-surface-2" onclick={() => compose(n)}>
				<span class="truncate text-[15px] font-semibold">{n.title || t('me.notes.untitled')}</span>
				{#if n.body}<span class="line-clamp-2 text-sm leading-snug text-muted">{n.body}</span>{/if}
				<span class="flex items-center gap-1.5 text-xs text-subtle">
					<Lock size={11} />{t('me.notes.private')} · {t('me.notes.updated', { when: fmtRelative(n.updated_at) })}
				</span>
			</button>
		{/each}
	</ListGroup>
{/if}

<BottomSheet bind:open title={t(editing ? 'me.notes.edit' : 'me.notes.new')}>
	<div class="flex flex-col gap-4 pt-2">
		<FormField label={t('me.notes.title_label')} id="note-title">
			<input id="note-title" class="field" maxlength="120" placeholder={t('me.notes.title_placeholder')} bind:value={title} />
		</FormField>
		<FormField label={t('me.notes.body_label')} id="note-body">
			<textarea id="note-body" class="field" rows="6" maxlength="5000" placeholder={t('me.notes.body_placeholder')} bind:value={body}></textarea>
		</FormField>
		<Button block loading={saving && !confirmDelete} disabled={!canSave} onclick={save}>{t('common.save')}</Button>
		{#if editing}
			<Button block variant={confirmDelete ? 'danger' : 'ghost'} loading={saving && confirmDelete} onclick={remove}>
				{t(confirmDelete ? 'me.notes.confirm_delete' : 'me.notes.delete')}
			</Button>
		{/if}
	</div>
</BottomSheet>
