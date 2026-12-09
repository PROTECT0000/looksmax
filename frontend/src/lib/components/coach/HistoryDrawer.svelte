<script lang="ts">
	// Left side drawer with the chat history. Opens from the ☰ button in the coach header.
	import { goto } from '$app/navigation';
	import { SquarePen, Trash2, X } from '@lucide/svelte';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { api } from '#lib/api/client.js';
	import type { Conversation } from '#lib/api/types.js';
	import { fmtRelative, t } from '#lib/i18n/i18n.svelte.js';

	let {
		open = $bindable(false),
		currentId,
		onnew,
		ondeleted
	}: { open?: boolean; currentId: string; onnew: () => void; ondeleted?: (id: string) => void } = $props();

	let confirmId = $state<string | null>(null);
	let deletingId = $state<string | null>(null);

	async function remove(id: string) {
		deletingId = id;
		try {
			await api.del(`/coach/conversations/${id}`);
			items = (items ?? []).filter((c) => c.id !== id);
			ondeleted?.(id);
		} catch {
			toast.error(t('common.error'));
		} finally {
			deletingId = null;
			confirmId = null;
		}
	}

	let items = $state<Conversation[] | null>(null);
	let error = $state(false);
	let panel: HTMLElement | undefined = $state();

	// Refresh the list every time the drawer opens (titles/updated_at change as you chat).
	$effect(() => {
		if (!open) return;
		error = false;
		confirmId = null;
		api
			.get<Conversation[]>('/coach/conversations')
			.then((list) => (items = [...(list ?? [])].sort((a, b) => b.updated_at.localeCompare(a.updated_at))))
			.catch(() => (error = true));
		const prev = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		const onKey = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		document.addEventListener('keydown', onKey);
		queueMicrotask(() => panel?.focus());
		return () => {
			document.body.style.overflow = prev;
			document.removeEventListener('keydown', onKey);
		};
	});

	function openChat(id: string) {
		open = false;
		if (id !== currentId) goto(`/coach/${id}`);
	}

	function newChat() {
		open = false;
		onnew();
	}
</script>

{#if open}
	<div class="fixed inset-y-0 left-1/2 z-50 w-full max-w-[430px] -translate-x-1/2 overflow-hidden">
		<button type="button" class="absolute inset-0 animate-fade-in bg-black/55" aria-label={t('common.close')} onclick={() => (open = false)}></button>
		<div
			bind:this={panel}
			tabindex="-1"
			class="animate-slide-in-left absolute inset-y-0 left-0 flex w-[84%] flex-col bg-surface pt-[max(env(safe-area-inset-top),12px)] pb-[max(env(safe-area-inset-bottom),12px)] shadow-[8px_0_32px_rgba(0,0,0,0.4)] outline-none"
			role="dialog"
			aria-modal="true"
			aria-label={t('coach.history')}
		>
			<div class="flex items-center justify-between px-4 pb-2">
				<h2 class="text-[20px] font-semibold tracking-tight">{t('coach.history')}</h2>
				<button type="button" class="grid size-10 place-items-center rounded-full text-muted active:bg-surface-2" aria-label={t('common.close')} onclick={() => (open = false)}>
					<X size={20} />
				</button>
			</div>
			<div class="px-3 pb-2">
				<button type="button" class="flex min-h-11 w-full items-center gap-3 rounded-2xl px-3 text-[15px] font-semibold active:bg-surface-2" onclick={newChat}>
					<SquarePen size={19} />{t('coach.new_chat')}
				</button>
			</div>
			<div class="no-scrollbar flex-1 overflow-y-auto px-3">
				{#if items === null && !error}
					{#each [0, 1, 2, 3] as i (i)}<div class="mx-3 my-3 h-10 animate-pulse rounded-xl bg-surface-2"></div>{/each}
				{:else if error}
					<p class="px-3 py-4 text-sm text-muted">{t('common.error')}</p>
				{:else if items && items.length === 0}
					<p class="px-3 py-4 text-sm text-muted">{t('coach.no_history')}</p>
				{:else if items}
					<p class="px-3 pt-2 pb-1 text-[12px] font-semibold tracking-wide text-subtle uppercase">{t('coach.recent')}</p>
					<ul class="flex flex-col">
						{#each items as c (c.id)}
							{@const on = c.id === currentId}
							<li class="flex items-center rounded-2xl {on ? 'bg-surface-2' : ''}">
								{#if confirmId === c.id}
									<div class="flex min-h-[60px] w-full items-center gap-2 px-3">
										<span class="min-w-0 flex-1 truncate text-[14px] font-medium">{t('coach.delete_confirm')}</span>
										<button type="button" class="h-9 rounded-full px-3 text-[13px] font-semibold text-muted active:bg-surface-3" onclick={() => (confirmId = null)}>
											{t('common.cancel')}
										</button>
										<button
											type="button"
											class="h-9 rounded-full bg-negative px-3.5 text-[13px] font-semibold text-white disabled:opacity-50"
											disabled={deletingId === c.id}
											onclick={() => remove(c.id)}
										>
											{t('coach.delete')}
										</button>
									</div>
								{:else}
									<button
										type="button"
										class="flex min-w-0 flex-1 flex-col items-start rounded-2xl px-3 py-2.5 text-left active:bg-surface-2"
										aria-current={on ? 'page' : undefined}
										onclick={() => openChat(c.id)}
									>
										<span class="line-clamp-1 text-[15px] {on ? 'font-semibold' : 'font-medium'}">{c.title || t('coach.untitled')}</span>
										<span class="text-[12px] text-muted">{fmtRelative(c.updated_at)}</span>
									</button>
									<button
										type="button"
										class="grid size-10 shrink-0 place-items-center rounded-full text-subtle active:bg-surface-3 active:text-negative"
										aria-label={t('coach.delete_named', { name: c.title || t('coach.untitled') })}
										onclick={() => (confirmId = c.id)}
									>
										<Trash2 size={17} />
									</button>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</div>
		</div>
	</div>
{/if}
