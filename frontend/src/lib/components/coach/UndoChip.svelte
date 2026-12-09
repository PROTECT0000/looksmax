<script lang="ts">
	import { Check, Undo2 } from '@lucide/svelte';
	import { api } from '#lib/api/client.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import type { UndoBlock } from './chat.svelte.js';

	let { block }: { block: UndoBlock } = $props();
	let busy = $state(false);

	async function undo() {
		busy = true;
		try {
			await api.post('/coach/undo', { kind: block.kind, target_id: block.target_id });
			block.done = true;
			toast.show(t('coach.undo.done'));
		} catch {
			toast.error(t('common.error'));
		} finally {
			busy = false;
		}
	}
</script>

<div class="inline-flex min-h-10 max-w-full items-center gap-2 rounded-full bg-surface-2 py-1 pr-1 pl-3 text-[13px]">
	<Check size={14} class="shrink-0 text-positive" aria-hidden="true" />
	<span class="min-w-0 truncate text-muted">{block.label || tOr(`coach.undo.kind.${block.kind}`, t('coach.undo.generic'))}</span>
	{#if block.done}
		<span class="px-3 text-xs font-medium text-subtle">{t('coach.undo.undone')}</span>
	{:else}
		<button
			type="button"
			class="inline-flex min-h-8 items-center gap-1 rounded-full bg-surface-3 px-3 text-xs font-semibold disabled:opacity-50"
			disabled={busy}
			onclick={undo}
		>
			<Undo2 size={13} />{t('common.undo')}
		</button>
	{/if}
</div>
