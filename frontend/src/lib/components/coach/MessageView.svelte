<script lang="ts">
	import Sources from './Sources.svelte';
	// One chat message: user bubble, or assistant blocks (tool chips, text, cards, actions, undo, errors).
	import { RotateCcw } from '@lucide/svelte';
	import Markdown from './Markdown.svelte';
	import ToolChips from './ToolChips.svelte';
	import ActionCard from './ActionCard.svelte';
	import FoodScanCard from './FoodScanCard.svelte';
	import SafetyNotice from './SafetyNotice.svelte';
	import UndoChip from './UndoChip.svelte';
	import FeedbackThumbs from './FeedbackThumbs.svelte';
	import type { Block, Chat, ToolBlock, UIMessage } from './chat.svelte.js';
	import type { FoodScan } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { msg, chat }: { msg: UIMessage; chat: Chat } = $props();

	type Group = { kind: 'tools'; tools: ToolBlock[] } | { kind: 'block'; block: Block };
	// Consecutive tool blocks render together as one chip row.
	const groups = $derived.by(() => {
		const out: Group[] = [];
		for (const b of msg.blocks) {
			const last = out[out.length - 1];
			if (b.type === 'tool') {
				if (last?.kind === 'tools') last.tools.push(b);
				else out.push({ kind: 'tools', tools: [b] });
			} else out.push({ kind: 'block', block: b });
		}
		return out;
	});
	const hasText = $derived(msg.blocks.some((b) => b.type === 'text' && b.text.trim()));
	const thinking = $derived(msg.streaming && !msg.blocks.some((b) => b.type === 'text' || (b.type === 'tool' && b.status === 'running')));
</script>

{#if msg.role === 'user'}
	<div class="flex flex-col items-end gap-1.5">
		{#if msg.photos.length}
			<div class="flex gap-1.5">
				{#each msg.photos as p, i (i)}
					<img src={p.url} alt={t('coach.attached_photo')} class="size-28 rounded-2xl object-cover" />
				{/each}
			</div>
		{/if}
		{#if msg.text}
			<div class="max-w-[85%] rounded-[20px] rounded-br-md bg-inverse px-4 py-2.5 text-[15px] leading-relaxed whitespace-pre-wrap text-inverse-text">
				{msg.text}
			</div>
		{/if}
	</div>
{:else}
	<div class="flex flex-col items-start gap-2.5" aria-busy={msg.streaming || undefined}>
		{#each groups as g, i (i)}
			{#if g.kind === 'tools'}
				<ToolChips tools={g.tools} collapsed={!msg.streaming} />
			{:else if g.block.type === 'text'}
				{#if g.block.text.trim()}
					<Markdown text={g.block.text} class="max-w-full pr-4" />
				{/if}
			{:else if g.block.type === 'action'}
				<ActionCard action={g.block} />
			{:else if g.block.type === 'card'}
				{#if g.block.kind === 'food_scan' && g.block.data && typeof g.block.data === 'object'}
					<FoodScanCard scan={g.block.data as FoodScan} />
				{/if}
			{:else if g.block.type === 'sources'}
				<Sources items={g.block.items} cited={g.block.cited} />
			{:else if g.block.type === 'undo'}
				<UndoChip block={g.block} />
			{:else if g.block.type === 'safety'}
				<SafetyNotice />
			{:else if g.block.type === 'error'}
				<div class="flex w-full items-center gap-3 rounded-2xl bg-surface-2 px-4 py-3" role="alert">
					<p class="flex-1 text-[13px] text-muted">{g.block.message || t('coach.error')}</p>
					{#if msg.retry && !chat.streaming}
						<button
							type="button"
							class="inline-flex min-h-9 items-center gap-1 rounded-full bg-surface-3 px-3 text-xs font-semibold"
							onclick={() => chat.retry(msg)}
						>
							<RotateCcw size={13} />{t('common.retry')}
						</button>
					{/if}
				</div>
			{/if}
		{/each}
		{#if thinking}
			<div class="flex h-6 items-center gap-1 px-1" aria-label={t('coach.thinking')}>
				{#each [0, 1, 2] as d (d)}
					<span class="size-1.5 animate-pulse rounded-full bg-muted" style:animation-delay="{d * 180}ms"></span>
				{/each}
			</div>
		{/if}
		{#if msg.stopped}<p class="text-xs text-subtle">{t('coach.stopped')}</p>{/if}
		{#if !msg.streaming && msg.id && hasText}
			<FeedbackThumbs targetKind="message" targetId={msg.id} class="-ml-2" />
		{/if}
	</div>
{/if}
