<script lang="ts">
	// Skincare product catalog: search + category / price filters; tap a product for details and "add to routine".
	import { Search } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import Card from '#lib/components/ui/Card.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import ProductSheet from '#lib/components/me/skin/ProductSheet.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';
	import type { Product } from '#lib/api/types.js';

	const CATEGORIES = ['cleanser', 'toner', 'serum', 'treatment', 'exfoliant', 'moisturizer', 'sunscreen', 'other'];
	const PRICES = ['low', 'mid', 'high'];

	let q = $state('');
	let query = $state('');
	let category = $state('');
	let price = $state('');
	let rx = $state('');

	const results = resource(() =>
		api.get<Product[]>('/skincare/products', {
			query: { q: query || undefined, category: category || undefined, max_price_tier: price || undefined, rx: rx || undefined, limit: 60 }
		})
	);
	$effect(() => {
		void query;
		void category;
		void price;
		void rx;
		results.load();
	});
	const setQuery = debounce((v: string) => (query = v.trim()), 300);

	let picked = $state<Product | null>(null);
	let detailOpen = $state(false);
</script>

<Header title={t('me.skin.catalog.title')} back="/me/skin" />

<div class="sticky top-0 z-10 -mx-4 bg-bg px-4 pt-1 pb-3">
	<div class="relative">
		<Search size={18} class="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-muted" />
		<input
			class="field pl-11"
			type="search"
			placeholder={t('me.skin.catalog.placeholder')}
			aria-label={t('me.skin.catalog.title')}
			bind:value={q}
			oninput={() => setQuery(q)}
		/>
	</div>
</div>

<div class="flex flex-col gap-3">
	<div class="no-scrollbar -mx-4 overflow-x-auto px-4">
		<div class="w-max pr-4">
			<ChoiceChips
				size="sm"
				label={t('me.skin.step_category')}
				options={[{ value: '', label: t('me.skin.catalog.all') }, ...CATEGORIES.map((c) => ({ value: c, label: tOr(`me.skin.cat.${c}`, c) }))]}
				bind:value={category}
			/>
		</div>
	</div>
	<ChoiceChips
		size="sm"
		label={t('me.skin.catalog.price')}
		options={[{ value: '', label: t('me.skin.catalog.any_price') }, ...PRICES.map((p) => ({ value: p, label: t(`me.skin.catalog.max_price.${p}`) }))]}
		bind:value={price}
	/>
	<ChoiceChips
		size="sm"
		label={t('me.skin.catalog.rx_filter')}
		options={[
			{ value: '', label: t('me.skin.catalog.rx_all') },
			{ value: 'exclude', label: t('me.skin.catalog.rx_otc') },
			{ value: 'only', label: t('me.skin.catalog.rx') }
		]}
		bind:value={rx}
	/>

	{#if results.initial}
		{#each [0, 1, 2, 3, 4] as i (i)}<Skeleton class="h-20 w-full" rounded="rounded-2xl" />{/each}
	{:else if results.error && !results.data}
		<Card><ErrorState error={results.error} onretry={() => results.load()} /></Card>
	{:else if results.data && results.data.length === 0}
		<Card><EmptyState icon={Search} title={t('me.skin.catalog.empty')} body={t('me.skin.catalog.empty_body')} /></Card>
	{:else if results.data}
		<ul class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface {results.loading ? 'opacity-60' : ''}">
			{#each results.data as p (p.id)}
				<li>
					<button
						type="button"
						class="flex min-h-16 w-full flex-col items-start justify-center gap-1 px-4 py-3 text-left active:bg-surface-2"
						onclick={() => {
							picked = p;
							detailOpen = true;
						}}
					>
						<span class="text-[15px] font-medium">{p.name}</span>
						{#if p.rx}<span class="text-[12px] font-semibold text-negative">{t('me.skin.catalog.rx')}</span>{/if}
						<span class="text-[13px] text-muted">
							{[p.brand, tOr(`me.skin.cat.${p.category}`, p.category), p.price_tier ? tOr(`me.skin.price.${p.price_tier}`, p.price_tier) : '']
								.filter(Boolean)
								.join(' · ')}
						</span>
						{#if p.actives?.length}
							<span class="mt-0.5 flex flex-wrap gap-1">
								{#each p.actives.slice(0, 3) as a (a)}<span class="rounded-full bg-surface-2 px-2 py-0.5 text-[11px] font-medium text-muted">{a}</span>{/each}
							</span>
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>

<ProductSheet bind:open={detailOpen} bind:product={picked} />
