<script lang="ts">
	// Thumbs up/down for any AI output → POST /feedback.
	import { ThumbsDown, ThumbsUp } from '@lucide/svelte';
	import { api } from '#lib/api/client.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { targetKind, targetId, class: cls = '' }: { targetKind: string; targetId: string; class?: string } = $props();
	let rating = $state<-1 | 1 | null>(null);

	async function rate(r: -1 | 1) {
		const prev = rating;
		rating = r;
		try {
			await api.post('/feedback', { target_kind: targetKind, target_id: targetId, rating: r });
			toast.show(t('feedback.thanks'));
		} catch {
			rating = prev;
			toast.error(t('common.error'));
		}
	}
</script>

<div class="flex items-center gap-1 {cls}">
	<button
		type="button"
		class="grid size-9 place-items-center rounded-full transition-colors {rating === 1 ? 'bg-surface-3 text-text' : 'text-subtle active:bg-surface-2'}"
		aria-label={t('feedback.helpful')}
		aria-pressed={rating === 1}
		onclick={() => rate(1)}
	>
		<ThumbsUp size={16} />
	</button>
	<button
		type="button"
		class="grid size-9 place-items-center rounded-full transition-colors {rating === -1 ? 'bg-surface-3 text-text' : 'text-subtle active:bg-surface-2'}"
		aria-label={t('feedback.not_helpful')}
		aria-pressed={rating === -1}
		onclick={() => rate(-1)}
	>
		<ThumbsDown size={16} />
	</button>
</div>
