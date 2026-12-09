<script lang="ts">
	// Skin log list + add sheet. Logs with a photo open a detail sheet with their spot markers.
	import { Plus } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import PhotoCapture from '#lib/components/ui/PhotoCapture.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import type { Photo, SkinLog } from '#lib/api/types.js';
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { addOpen = $bindable(false) }: { addOpen?: boolean } = $props();

	const logs = resource(() => api.get<SkinLog[]>('/skincare/logs'));
	$effect(() => {
		logs.load();
	});
	const sorted = $derived([...(logs.data ?? [])].sort((a, b) => b.logged_on.localeCompare(a.logged_on)));

	let photo = $state<Photo | null>(null);
	let condition = $state<number | null>(null);
	let notes = $state('');
	let saving = $state(false);
	let detail = $state<SkinLog | null>(null);
	let detailOpen = $state(false);

	async function save() {
		if (!condition) return;
		saving = true;
		try {
			await api.post('/skincare/logs', { photo_id: photo?.id, condition, notes: notes.trim() });
			toast.success(t('me.skin.log_saved'));
			addOpen = false;
			photo = null;
			condition = null;
			notes = '';
			logs.load();
		} catch {
			toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}
</script>

<section>
	<div class="mb-2 flex items-center justify-between px-1">
		<h2 class="text-[17px] font-semibold">{t('me.skin.logs')}</h2>
		<Button variant="secondary" size="sm" onclick={() => (addOpen = true)}><Plus size={16} />{t('me.skin.add_log')}</Button>
	</div>
	{#if logs.initial}
		<Skeleton class="h-20 w-full" rounded="rounded-[20px]" />
	{:else if logs.error}
		<ErrorState error={logs.error} onretry={() => logs.load()} />
	{:else if !sorted.length}
		<p class="rounded-[20px] bg-surface p-4 text-sm text-muted">{t('me.skin.no_logs')}</p>
	{:else}
		<ul class="flex flex-col gap-2">
			{#each sorted as l (l.id)}
				<li>
					<button
						type="button"
						class="flex w-full items-center gap-3 rounded-[20px] bg-surface p-3 text-left active:bg-surface-2"
						disabled={!l.photo}
						onclick={() => ((detail = l), (detailOpen = true))}
					>
						{#if l.photo}
							<img src={l.photo.url} alt="" class="size-14 shrink-0 rounded-2xl object-cover" />
						{:else}
							<span class="size-14 shrink-0 rounded-2xl bg-surface-2"></span>
						{/if}
						<div class="min-w-0 flex-1">
							<p class="text-[13px] text-muted">{fmtDate(l.logged_on, { weekday: 'short', day: 'numeric', month: 'short' })}</p>
							<p class="text-[15px] font-semibold">{t(`me.skin.condition_${Math.min(5, Math.max(1, Math.round(l.condition)))}`)}</p>
							{#if l.notes}<p class="truncate text-[13px] text-muted">{l.notes}</p>{/if}
						</div>
						<span class="flex shrink-0 gap-0.5" aria-label={t('me.skin.condition_value', { n: l.condition })}>
							{#each [1, 2, 3, 4, 5] as d (d)}<span class="h-4 w-1.5 rounded-full {d <= l.condition ? 'bg-text' : 'bg-surface-3'}"></span>{/each}
						</span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<BottomSheet bind:open={addOpen} title={t('me.skin.add_log')}>
	<div class="flex flex-col gap-5 pt-1">
		<PhotoCapture kind="skin" bind:photo facing="user" aspect="1 / 1" label={t('me.skin.log_photo')} hint={t('common.optional')} />
		<FormField label={t('me.skin.condition_q')}>
			<div class="grid grid-cols-5 gap-2" role="radiogroup" aria-label={t('me.skin.condition_q')}>
				{#each [1, 2, 3, 4, 5] as n (n)}
					<button
						type="button"
						role="radio"
						aria-checked={condition === n}
						class="flex min-h-16 flex-col items-center justify-center gap-1 rounded-2xl text-center transition-colors {condition === n ? 'bg-inverse text-inverse-text' : 'bg-surface-2'}"
						onclick={() => (condition = n)}
					>
						<span class="num text-lg font-semibold">{n}</span>
						<span class="text-[10px] leading-tight {condition === n ? '' : 'text-muted'}">{t(`me.skin.condition_${n}`)}</span>
					</button>
				{/each}
			</div>
		</FormField>
		<FormField label={t('me.skin.notes')} id="skin-notes">
			<textarea id="skin-notes" class="field" rows="3" bind:value={notes} placeholder={t('me.skin.notes_placeholder')}></textarea>
		</FormField>
		<Button block loading={saving} disabled={!condition} onclick={save}>{t('common.save')}</Button>
	</div>
</BottomSheet>

<BottomSheet bind:open={detailOpen} title={detail ? fmtDate(detail.logged_on, { weekday: 'long', day: 'numeric', month: 'long' }) : ''}>
	{#if detail?.photo}
		<VisionOverlay
			src={detail.photo.url}
			width={detail.photo.analysis_width}
			height={detail.photo.analysis_height}
			annotations={detail.annotations ?? []}
			alt={t('me.skin.log_photo')}
			showLabels={false}
		/>
		{#if detail.notes}<p class="mt-3 text-[15px] leading-relaxed">{detail.notes}</p>{/if}
	{/if}
</BottomSheet>
