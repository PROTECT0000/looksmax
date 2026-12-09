<script lang="ts">
	// A change the coach proposes (plan/routine/workout). Nothing changes until the user approves.
	import { Check, ClipboardList, X } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import { api } from '#lib/api/client.js';
	import type { ActionResult } from '#lib/api/types.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';
	import { haptic } from '#lib/util/haptics.js';
	import type { ActionBlock } from './chat.svelte.js';

	let { action }: { action: ActionBlock } = $props();
	let busy = $state<'approve' | 'reject' | null>(null);
	let showDetails = $state(false);

	const pending = $derived(action.status === 'pending' || action.status === 'proposed' || !action.status);
	const approved = $derived(/approv|appl|done|succe|execut/i.test(action.status));
	const rows = $derived(previewRows(action.payload));

	function previewRows(p: unknown): { k: string; v: string }[] {
		if (!p || typeof p !== 'object') return [];
		return Object.entries(p as Record<string, unknown>)
			.slice(0, 8)
			.map(([k, v]) => ({
				k: k.replaceAll('_', ' '),
				v:
					typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean'
						? String(v)
						: Array.isArray(v)
							? v.map((x) => (typeof x === 'object' && x ? String((x as Record<string, unknown>).name ?? (x as Record<string, unknown>).title ?? JSON.stringify(x)) : String(x))).join(', ')
							: JSON.stringify(v)
			}));
	}

	async function decide(approve: boolean) {
		busy = approve ? 'approve' : 'reject';
		try {
			const r = await api.post<ActionResult>(`/coach/actions/${action.action_id}`, { approve });
			action.status = r?.status ?? (approve ? 'approved' : 'rejected');
			action.result = r?.result;
			haptic(approve ? [8, 40, 8] : 8);
			toast.success(t(approve ? 'coach.action.applied' : 'coach.action.dismissed'));
		} catch {
			toast.error(t('common.error'));
		} finally {
			busy = null;
		}
	}
</script>

<div class="w-full rounded-[20px] bg-surface-2 p-4 ring-1 ring-border ring-inset">
	<div class="flex items-start gap-3">
		<span class="grid size-9 shrink-0 place-items-center rounded-full bg-surface-3"><ClipboardList size={17} /></span>
		<div class="min-w-0 flex-1">
			<p class="text-xs font-medium text-muted">{tOr(`coach.action.kind.${action.kind}`, t('coach.action.title'))}</p>
			<p class="mt-0.5 text-[15px] leading-snug font-semibold">{action.summary}</p>
		</div>
	</div>

	{#if rows.length}
		<button type="button" class="mt-2 min-h-9 text-[13px] font-medium text-muted underline-offset-2 active:text-text" onclick={() => (showDetails = !showDetails)}>
			{t(showDetails ? 'coach.action.hide_details' : 'coach.action.details')}
		</button>
		{#if showDetails}
			<dl class="mt-1 flex flex-col gap-1.5 rounded-2xl bg-surface-3 p-3 text-[13px]">
				{#each rows as r (r.k)}
					<div class="flex gap-3">
						<dt class="w-28 shrink-0 text-muted first-letter:uppercase">{r.k}</dt>
						<dd class="min-w-0 flex-1 break-words">{r.v}</dd>
					</div>
				{/each}
			</dl>
		{/if}
	{/if}

	{#if pending}
		<div class="mt-3 flex gap-2">
			<Button size="sm" class="flex-1" loading={busy === 'approve'} disabled={busy !== null} onclick={() => decide(true)}>
				<Check size={16} />{t('coach.action.approve')}
			</Button>
			<Button size="sm" variant="secondary" class="flex-1" loading={busy === 'reject'} disabled={busy !== null} onclick={() => decide(false)}>
				<X size={16} />{t('coach.action.reject')}
			</Button>
		</div>
		<p class="mt-2 text-xs text-subtle">{t('coach.action.note')}</p>
	{:else}
		<div class="mt-3">
			<Badge tone={approved ? 'positive' : 'neutral'}>{t(approved ? 'coach.action.status_approved' : 'coach.action.status_rejected')}</Badge>
		</div>
	{/if}
</div>
