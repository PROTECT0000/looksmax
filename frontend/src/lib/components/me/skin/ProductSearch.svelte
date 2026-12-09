<script lang="ts">
	// Product catalog search (GET /skincare/products) with a dupe finder for the picked product.
	import { ChevronLeft, Search } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import ProductList from './ProductList.svelte';
	import { api } from '#lib/api/client.js';
	import type { Product } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';

	let { open = $bindable(false), initial = null }: { open?: boolean; initial?: Product | null } = $props();

	let q = $state('');
	let results = $state<Product[] | null>(null);
	let loading = $state(false);
	let error = $state<unknown>(null);
	let picked = $state<Product | null>(null);
	let dupes = $state<(Product & { similarity?: number })[] | null>(null);

	$effect(() => {
		if (open && initial) pick(initial);
	});

	async function search() {
		loading = true;
		error = null;
		try {
			results = (await api.get<Product[]>('/skincare/products', { query: { q: q.trim() || undefined } })) ?? [];
		} catch (e) {
			error = e;
		} finally {
			loading = false;
		}
	}
	const debounced = debounce(search, 350);
	$effect(() => {
		if (open && results === null && !picked) search();
	});

	async function pick(p: Product) {
		picked = p;
		dupes = null;
		error = null;
		try {
			dupes = (await api.get<(Product & { similarity?: number })[]>(`/skincare/products/${p.id}/dupes`)) ?? [];
		} catch (e) {
			error = e;
		}
	}
	const ingredients = $derived(picked ? (Array.isArray(picked.ingredients) ? picked.ingredients.join(', ') : picked.ingredients) : '');
</script>

<BottomSheet bind:open title={t(picked ? 'me.skin.dupes_title' : 'me.skin.products_title')} fullHeight onclose={() => (picked = null)}>
	{#if picked}
		<button type="button" class="-ml-1 mb-2 inline-flex min-h-10 items-center gap-1 text-sm font-medium text-muted" onclick={() => (picked = null)}>
			<ChevronLeft size={18} />{t('me.skin.back_to_search')}
		</button>
		<div class="rounded-[20px] bg-surface-2 p-4">
			<p class="text-xs text-muted">{picked.brand}</p>
			<p class="text-[17px] font-semibold">{picked.name}</p>
			{#if picked.description}<p class="mt-1.5 text-[13px] leading-relaxed text-muted">{picked.description}</p>{/if}
			{#if picked.actives?.length}<p class="mt-2 text-[13px]"><span class="font-semibold">{t('me.skin.actives')}</span> {picked.actives.join(', ')}</p>{/if}
			{#if ingredients}<p class="mt-2 line-clamp-3 text-xs text-subtle">{ingredients}</p>{/if}
		</div>
		<h3 class="mt-5 mb-2 px-1 text-[13px] font-medium text-muted">{t('me.skin.dupes_sub')}</h3>
		{#if error}
			<ErrorState {error} onretry={() => picked && pick(picked)} />
		{:else if dupes === null}
			<Skeleton class="h-40 w-full" rounded="rounded-[20px]" />
		{:else if !dupes.length}
			<EmptyState title={t('me.skin.no_dupes')} />
		{:else}
			<ProductList products={dupes} />
		{/if}
	{:else}
		<div class="relative">
			<Search size={18} class="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-muted" />
			<input class="field pl-11" type="search" placeholder={t('me.skin.product_search')} aria-label={t('me.skin.product_search')} bind:value={q} oninput={debounced} />
		</div>
		<div class="mt-4 transition-opacity {loading && results ? 'opacity-60' : ''}">
			{#if error}
				<ErrorState {error} onretry={search} />
			{:else if results === null}
				<Skeleton class="h-48 w-full" rounded="rounded-[20px]" />
			{:else if !results.length}
				<EmptyState icon={Search} title={t('me.skin.no_products')} />
			{:else}
				<p class="mb-2 px-1 text-xs text-muted">{t('me.skin.tap_for_dupes')}</p>
				<ProductList products={results} onselect={pick} />
			{/if}
		</div>
	{/if}
</BottomSheet>
