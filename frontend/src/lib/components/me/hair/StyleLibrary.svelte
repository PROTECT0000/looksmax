<script lang="ts">
	// Hairstyle library: search + texture / face shape filters, details with similar styles.
	import { ChevronLeft, Search } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import HairTryOn from './HairTryOn.svelte';
	import { api } from '#lib/api/client.js';
	import type { Hairstyle } from '#lib/api/types.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';

	let { open = $bindable(false), faceShape = null }: { open?: boolean; faceShape?: string | null } = $props();

	let q = $state('');
	let texture = $state<string | null>(null);
	let shape = $state<string | null>(null);
	let results = $state<Hairstyle[] | null>(null);
	let loading = $state(false);
	let error = $state<unknown>(null);
	let picked = $state<Hairstyle | null>(null);
	let similar = $state<Hairstyle[] | null>(null);

	async function search() {
		loading = true;
		error = null;
		try {
			results =
				(await api.get<Hairstyle[]>('/hair/styles', {
					query: { q: q.trim() || undefined, texture: texture ?? undefined, face_shape: shape ?? undefined }
				})) ?? [];
		} catch (e) {
			error = e;
		} finally {
			loading = false;
		}
	}
	const debounced = debounce(search, 350);
	$effect(() => {
		if (open && results === null) {
			if (faceShape && shape === null) shape = faceShape;
			search();
		}
	});

	async function pick(s: Hairstyle) {
		picked = s;
		similar = null;
		try {
			similar = (await api.get<Hairstyle[]>(`/hair/styles/${s.id}/similar`)) ?? [];
		} catch {
			similar = [];
		}
	}

	const textures = ['straight', 'wavy', 'curly', 'coily'];
	const shapes = ['oval', 'round', 'square', 'oblong', 'heart', 'diamond', 'triangle'];
	const toggleOpt = (cur: string | null, v: string | null) => (cur === v ? null : v);
</script>

{#snippet styleRow(s: Hairstyle)}
	<button type="button" class="flex min-h-14 w-full flex-col gap-1 px-4 py-3 text-left active:bg-surface-3" onclick={() => pick(s)}>
		<span class="text-[15px] font-semibold">{s.name}</span>
		<span class="line-clamp-2 text-[13px] text-muted">{s.description}</span>
	</button>
{/snippet}

<BottomSheet bind:open title={picked ? picked.name : t('me.hair.library')} fullHeight onclose={() => (picked = null)}>
	{#if picked}
		<button type="button" class="-ml-1 mb-2 inline-flex min-h-10 items-center gap-1 text-sm font-medium text-muted" onclick={() => (picked = null)}>
			<ChevronLeft size={18} />{t('me.hair.back_to_library')}
		</button>
		<p class="text-[15px] leading-relaxed text-muted">{picked.description}</p>
		<div class="mt-3 flex flex-wrap gap-1.5">
			{#if picked.maintenance}<Badge tone="neutral">{t('me.hair.maintenance', { level: tOr(`me.hair.maint.${picked.maintenance}`, picked.maintenance) })}</Badge>{/if}
			{#each picked.hair_textures ?? [] as x (x)}<Badge tone="neutral" dot={false}>{tOr(`me.hair.texture.${x}`, x)}</Badge>{/each}
			{#each picked.lengths ?? [] as x (x)}<Badge tone="neutral" dot={false}>{tOr(`me.hair.length.${x}`, x)}</Badge>{/each}
		</div>
		{#if picked.face_shapes?.length}
			<p class="mt-3 text-[13px] text-muted">{t('me.hair.suits', { shapes: picked.face_shapes.map((s) => tOr(`me.shape.${s}`, s)).join(', ') })}</p>
		{/if}
		{#key picked.id}<HairTryOn styleId={picked.id} styleName={picked.name} class="mt-4" />{/key}
		<h3 class="mt-6 mb-2 px-1 text-[13px] font-medium text-muted">{t('me.hair.similar')}</h3>
		{#if similar === null}
			<Skeleton class="h-32 w-full" rounded="rounded-[20px]" />
		{:else if !similar.length}
			<p class="px-1 text-sm text-muted">{t('me.hair.no_similar')}</p>
		{:else}
			<div class="divide-y divide-border overflow-hidden rounded-[20px] bg-surface-2">
				{#each similar as s (s.id)}{@render styleRow(s)}{/each}
			</div>
		{/if}
	{:else}
		<div class="relative">
			<Search size={18} class="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-muted" />
			<input class="field pl-11" type="search" placeholder={t('me.hair.search')} aria-label={t('me.hair.search')} bind:value={q} oninput={debounced} />
		</div>
		<p class="mt-4 mb-2 px-1 text-[13px] font-medium text-muted">{t('me.hair.texture')}</p>
		<div class="flex flex-wrap gap-2">
			{#each textures as x (x)}
				<button
					type="button"
					aria-pressed={texture === x}
					class="min-h-9 rounded-full px-3 text-[13px] font-medium {texture === x ? 'bg-inverse text-inverse-text' : 'bg-surface-2'}"
					onclick={() => ((texture = toggleOpt(texture, x)), search())}>{tOr(`me.hair.texture.${x}`, x)}</button
				>
			{/each}
		</div>
		<p class="mt-4 mb-2 px-1 text-[13px] font-medium text-muted">{t('me.hair.face_shape')}</p>
		<div class="flex flex-wrap gap-2">
			{#each shapes as x (x)}
				<button
					type="button"
					aria-pressed={shape === x}
					class="min-h-9 rounded-full px-3 text-[13px] font-medium {shape === x ? 'bg-inverse text-inverse-text' : 'bg-surface-2'}"
					onclick={() => ((shape = toggleOpt(shape, x)), search())}>{tOr(`me.shape.${x}`, x)}</button
				>
			{/each}
		</div>
		<div class="mt-5 transition-opacity {loading && results ? 'opacity-60' : ''}">
			{#if error}
				<ErrorState {error} onretry={search} />
			{:else if results === null}
				<Skeleton class="h-48 w-full" rounded="rounded-[20px]" />
			{:else if !results.length}
				<EmptyState icon={Search} title={t('me.hair.no_styles')} />
			{:else}
				<div class="divide-y divide-border overflow-hidden rounded-[20px] bg-surface-2">
					{#each results as s (s.id)}{@render styleRow(s)}{/each}
				</div>
			{/if}
		</div>
	{/if}
</BottomSheet>
