<script lang="ts">
	// The coach chat screen. Used by /coach (a new draft chat) and /coach/[id] (an existing one).
	import ModePicker from './ModePicker.svelte';
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import HistoryDrawer from './HistoryDrawer.svelte';
	import { page } from '$app/state';
	import { goto, replaceState } from '$app/navigation';
	import { tick, untrack } from 'svelte';
	import { ArrowUp, ImagePlus, Menu, Square, SquarePen, X } from '@lucide/svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import MessageView from './MessageView.svelte';
	import { Chat } from './chat.svelte.js';
	import { uploadPhoto } from '#lib/media/image.js';
	import type { Photo } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { session } from '#lib/api/session.svelte.js';

	let { id }: { id: string } = $props();

	// A fresh Chat per conversation; "new chat" swaps in a new draft without leaving /coach.
	let chat = $state(untrack(() => new Chat(id)));
	let drawerOpen = $state(false);

	function newChat() {
		if (chat.isDraft && chat.messages.length === 0) return;
		if (page.route.id === '/(app)/coach') {
			chat.stop();
			chat = new Chat('new');
			replaceState('/coach', {});
		} else {
			goto('/coach');
		}
	}
	let text = $state('');
	let attachment = $state<{ preview: string; photo: Photo | null; uploading: boolean } | null>(null);
	let fileInput: HTMLInputElement | undefined = $state();
	let textarea: HTMLTextAreaElement | undefined = $state();

	$effect(() => {
		const c = chat;
		// Draft chats get their real URL as soon as the first message creates the conversation.
		c.onCreated = (id) => replaceState(`/coach/${id}`, {});
		c.load().then(async () => {
			const q = page.url.searchParams.get('q');
			if (q && c.messages.length === 0) send(q);
			await tick();
			scrollToEnd(false);
		});
		return () => c.stop();
	});

	function nearBottom() {
		return window.innerHeight + window.scrollY >= document.body.scrollHeight - 160;
	}
	function scrollToEnd(smooth = true) {
		window.scrollTo({ top: document.body.scrollHeight, behavior: smooth ? 'smooth' : 'auto' });
	}

	// Follow the stream while the user is at the bottom.
	$effect(() => {
		const last = chat.messages[chat.messages.length - 1];
		void last?.blocks.length;
		void last?.text;
		if (nearBottom()) tick().then(() => scrollToEnd(false));
	});

	async function pick(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		const preview = URL.createObjectURL(file);
		attachment = { preview, photo: null, uploading: true };
		try {
			const photo = await uploadPhoto(file, 'chat');
			if (attachment?.preview === preview) attachment = { preview, photo, uploading: false };
		} catch {
			attachment = null;
			toast.error(t('photo.failed'));
		}
	}

	async function send(q?: string) {
		const body = (q ?? text).trim();
		if ((!body && !attachment?.photo) || chat.streaming || attachment?.uploading) return;
		const photo_ids = attachment?.photo ? [attachment.photo.id] : [];
		const previews = attachment ? [{ url: attachment.preview }] : [];
		if (!q) text = '';
		attachment = null;
		resize();
		await tick();
		scrollToEnd();
		await chat.send(body, photo_ids, previews);
	}

	function resize() {
		if (!textarea) return;
		textarea.style.height = 'auto';
		textarea.style.height = `${Math.min(140, textarea.scrollHeight)}px`;
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && matchMedia('(pointer: fine)').matches) {
			e.preventDefault();
			send();
		}
	}

	const greeting = $derived.by(() => {
		const h = new Date().getHours();
		const part = h >= 4 && h < 11 ? 'morning' : h >= 11 && h < 15 ? 'afternoon' : h >= 15 && h < 19 ? 'evening' : 'night';
		const name = session.user?.display_name?.trim().split(/\s+/)[0];
		return name ? t(`coach.greeting.${part}_name`, { name }) : t(`coach.greeting.${part}`);
	});
</script>

<div class="sticky top-0 z-30 -mx-4 -mt-[max(env(safe-area-inset-top),16px)] mb-4 flex items-center gap-1 bg-bg/85 px-2 pt-[max(env(safe-area-inset-top),8px)] pb-2 backdrop-blur-xl">
	<button type="button" class="grid size-11 place-items-center rounded-full text-text active:bg-surface-2" aria-label={t('coach.history')} onclick={() => (drawerOpen = true)}>
		<Menu size={22} />
	</button>
	<div class="min-w-0 flex-1">
		<ModePicker instant={chat.instant} onchange={(v) => chat.setInstant(v)} />
	</div>
	<button type="button" class="grid size-11 place-items-center rounded-full text-text active:bg-surface-2 disabled:opacity-30" aria-label={t('coach.new_chat')} disabled={chat.isDraft && chat.messages.length === 0} onclick={newChat}>
		<SquarePen size={20} />
	</button>
</div>

<HistoryDrawer
	bind:open={drawerOpen}
	currentId={chat.id}
	onnew={newChat}
	ondeleted={(id) => {
		// Deleting the open chat drops you into a fresh one.
		if (id !== chat.id) return;
		if (page.route.id === '/(app)/coach') {
			chat.stop();
			chat = new Chat('new');
			replaceState('/coach', {});
		} else {
			goto('/coach');
		}
	}}
/>

<div class="flex flex-col gap-5 pb-36" aria-live="polite">
	{#if chat.loading}
		<Skeleton class="ml-auto h-12 w-2/3" rounded="rounded-[20px]" />
		<Skeleton class="h-24 w-5/6" rounded="rounded-[20px]" />
	{:else if chat.loadError}
		<ErrorState error={chat.loadError} onretry={() => chat.load()} />
	{:else if chat.messages.length === 0}
		<!-- Empty chat: just a time-of-day greeting, centered. -->
		<div class="flex min-h-[55dvh] flex-col items-center justify-center gap-4 px-6 text-center">
			<AiSparkle size={40} />
			<p class="text-[26px] leading-tight font-semibold tracking-tight">{greeting}</p>
		</div>
	{:else}
		{#each chat.messages as msg (msg.key)}
			<MessageView {msg} {chat} />
		{/each}
	{/if}
</div>

<div class="fixed inset-x-0 bottom-[calc(max(env(safe-area-inset-bottom),10px)+70px)] z-30 mx-auto w-full max-w-[430px] px-3 pb-1.5">
	<div class="rounded-[24px] bg-surface p-1.5 shadow-[0_-4px_24px_rgba(0,0,0,0.25)] ring-1 ring-border">
		{#if attachment}
			<div class="relative m-1.5 inline-block">
				<img src={attachment.preview} alt={t('coach.attached_photo')} class="size-16 rounded-xl object-cover {attachment.uploading ? 'opacity-50' : ''}" />
				{#if attachment.uploading}
					<span class="absolute inset-0 m-auto size-5 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
				{/if}
				<button
					type="button"
					class="absolute -top-2 -right-2 grid size-7 place-items-center rounded-full bg-inverse text-inverse-text"
					aria-label={t('coach.remove_photo')}
					onclick={() => (attachment = null)}><X size={14} /></button
				>
			</div>
		{/if}
		<div class="flex items-end gap-1">
			<button
				type="button"
				class="grid size-11 shrink-0 place-items-center rounded-full text-muted active:bg-surface-2"
				aria-label={t('coach.attach')}
				onclick={() => fileInput?.click()}
			>
				<ImagePlus size={21} />
			</button>
			<textarea
				bind:this={textarea}
				bind:value={text}
				rows="1"
				placeholder={t('coach.placeholder')}
				aria-label={t('coach.placeholder')}
				class="max-h-36 min-h-11 flex-1 resize-none bg-transparent py-2.5 text-[15px] leading-snug outline-none placeholder:text-subtle"
				oninput={resize}
				{onkeydown}
			></textarea>
			{#if chat.streaming}
				<button
					type="button"
					class="grid size-11 shrink-0 place-items-center rounded-full bg-surface-3 text-text"
					aria-label={t('coach.stop')}
					onclick={() => chat.stop()}
				>
					<Square size={15} fill="currentColor" />
				</button>
			{:else}
				<button
					type="button"
					class="grid size-11 shrink-0 place-items-center rounded-full bg-inverse text-inverse-text transition disabled:opacity-30"
					aria-label={t('coach.send')}
					disabled={(!text.trim() && !attachment?.photo) || attachment?.uploading}
					onclick={() => send()}
				>
					<ArrowUp size={20} strokeWidth={2.4} />
				</button>
			{/if}
		</div>
	</div>
	<input bind:this={fileInput} type="file" accept="image/*,.heic,.heif" class="hidden" onchange={pick} />
</div>
