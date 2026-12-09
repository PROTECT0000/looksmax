<script lang="ts">
	// Step name combobox: suggests common actives (tretinoin, azelaic acid, ...) and catalog products as you type.
	import { ChevronDown } from '@lucide/svelte';
	import { api } from '#lib/api/client.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';

	export type ActiveSuggestion = { key: string; name: string; category: string; slot: string; prescription?: boolean; kind: string; strength?: string };
	export type ProductSuggestion = { id: string; name: string; brand: string; category: string };
	export type Picked = { name: string; category: string; product_id: string | null };

	let { value = $bindable(''), id, onpick }: { value?: string; id: string; onpick?: (p: Picked) => void } = $props();

	let open = $state(false);
	let actives = $state<ActiveSuggestion[]>([]);
	let products = $state<ProductSuggestion[]>([]);
	let activeIdx = $state(-1);
	let reqSeq = 0;

	const options = $derived([
		...actives.map((a) => ({ type: 'active' as const, a })),
		...products.map((p) => ({ type: 'product' as const, p }))
	]);

	const fetchSuggestions = debounce(async (q: string) => {
		const seq = ++reqSeq;
		try {
			const res = await api.get<{ actives: ActiveSuggestion[]; products: ProductSuggestion[] }>('/skincare/actives', { query: { q } });
			if (seq !== reqSeq) return;
			actives = res.actives;
			products = res.products;
			activeIdx = -1;
		} catch {
			/* suggestions are optional */
		}
	}, 180);

	function oninput() {
		open = true;
		fetchSuggestions(value);
	}

	// Dropdown: opening without typing lists every common active.
	function openList() {
		open = true;
		fetchSuggestions(value.trim());
	}

	function choose(i: number) {
		const o = options[i];
		if (!o) return;
		if (o.type === 'active') {
			value = o.a.name;
			onpick?.({ name: o.a.name, category: o.a.category, product_id: null });
		} else {
			value = [o.p.brand, o.p.name].filter(Boolean).join(' ');
			onpick?.({ name: value, category: o.p.category, product_id: o.p.id });
		}
		open = false;
	}

	function onkeydown(e: KeyboardEvent) {
		if (!open || options.length === 0) return;
		if (e.key === 'ArrowDown') {
			e.preventDefault();
			activeIdx = (activeIdx + 1) % options.length;
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			activeIdx = (activeIdx - 1 + options.length) % options.length;
		} else if (e.key === 'Enter' && activeIdx >= 0) {
			e.preventDefault();
			choose(activeIdx);
		} else if (e.key === 'Escape') {
			open = false;
		}
	}
</script>

<div class="relative">
	<input
		{id}
		class="field pr-11"
		bind:value
		{oninput}
		{onkeydown}
		onfocus={openList}
		onblur={() => setTimeout(() => (open = false), 120)}
		role="combobox"
		aria-expanded={open && options.length > 0}
		aria-controls="{id}-list"
		aria-autocomplete="list"
		aria-activedescendant={activeIdx >= 0 ? `${id}-opt-${activeIdx}` : undefined}
		autocomplete="off"
		placeholder={t('me.skin.step_name_placeholder')}
		required
	/>
	<button
		type="button"
		tabindex="-1"
		class="absolute inset-y-0 right-0 grid w-11 place-items-center text-muted"
		aria-label={t('me.skin.show_options')}
		onpointerdown={(e) => e.preventDefault()}
		onclick={() => (open ? (open = false) : openList())}
	>
		<ChevronDown size={18} class="transition-transform {open && options.length ? 'rotate-180' : ''}" />
	</button>
	{#if open && options.length > 0}
		<ul id="{id}-list" role="listbox" class="absolute inset-x-0 top-[calc(100%+6px)] z-30 max-h-72 overflow-y-auto rounded-2xl bg-surface-3 py-1.5 shadow-[0_12px_32px_rgba(0,0,0,0.45)] ring-1 ring-border">
			{#each options as o, i (o.type === 'active' ? `a-${o.a.key}-${o.a.strength ?? ''}` : `p-${o.p.id}`)}
				<!-- Keyboard selection is handled by the combobox input (arrows + Enter), as in the ARIA combobox pattern. -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					id="{id}-opt-{i}"
					role="option"
					aria-selected={i === activeIdx}
					class="flex min-h-11 cursor-pointer items-center justify-between gap-3 px-4 py-2 text-[15px] {i === activeIdx ? 'bg-surface-2' : ''}"
					onpointerdown={(e) => e.preventDefault()}
					onclick={() => choose(i)}
				>
					{#if o.type === 'active'}
						<span class="min-w-0 truncate">{o.a.name}</span>
						<span class="flex shrink-0 items-center gap-1.5 text-[11px] font-medium text-muted">
							{#if o.a.prescription}<span class="rounded-full bg-warning/15 px-2 py-0.5 text-warning">{t('me.skin.rx')}</span>{/if}
							<span>{tOr(`me.skin.cat.${o.a.category}`, o.a.category)}</span>
						</span>
					{:else}
						<span class="min-w-0 truncate">{[o.p.brand, o.p.name].filter(Boolean).join(' ')}</span>
						<span class="shrink-0 text-[11px] font-medium text-muted">{tOr(`me.skin.cat.${o.p.category}`, o.p.category)}</span>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
