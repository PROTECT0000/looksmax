<script lang="ts">
	import type { Product } from '#lib/api/types.js';
	import { fmt, t, tOr } from '#lib/i18n/i18n.svelte.js';

	let { products, onselect }: { products: (Product & { similarity?: number })[]; onselect?: (p: Product) => void } = $props();
</script>

<ul class="divide-y divide-border overflow-hidden rounded-[20px] bg-surface-2">
	{#each products as p (p.id)}
		<li>
			<button type="button" class="flex min-h-14 w-full items-center gap-3 px-4 py-3 text-left active:bg-surface-3" onclick={() => onselect?.(p)} disabled={!onselect}>
				<div class="min-w-0 flex-1">
					<p class="text-xs text-muted">{p.brand}</p>
					<p class="text-[15px] leading-snug font-medium">{p.name}</p>
					<p class="mt-0.5 text-xs text-subtle">{tOr(`me.skin.cat.${p.category}`, p.category)} · {tOr(`me.skin.price.${p.price_tier}`, p.price_tier)}</p>
				</div>
				{#if typeof p.similarity === 'number'}
					<span class="num shrink-0 text-right">
						<span class="block text-[15px] font-semibold">{fmt(p.similarity * 100)}%</span>
						<span class="block text-[11px] text-muted">{t('me.skin.match')}</span>
					</span>
				{/if}
			</button>
		</li>
	{/each}
</ul>
