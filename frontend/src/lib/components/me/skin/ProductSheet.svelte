<script lang="ts">
	/*
	 * Product detail for the skincare catalog: actives, full ingredients, conflicts with the user's routine,
	 * similar products (dupes) and "add to routine" (AM/PM) with AI-written how-to-use.
	 */
	import { CircleAlert, CircleCheck } from '@lucide/svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import { api } from '#lib/api/client.js';
	import type { Frequency, Product, RoutineStep, SkinRoutine } from '#lib/api/types.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { open = $bindable(false), product = $bindable(null) }: { open?: boolean; product?: Product | null } = $props();

	type Conflict = { a: string; b: string; severity: string; reason: string; advice: string };
	let routine = $state<SkinRoutine | null>(null);
	let conflicts = $state<Conflict[] | null>(null);
	let dupes = $state<(Product & { similarity?: number })[] | null>(null);
	let showIngredients = $state(false);
	let slot = $state<'am' | 'pm'>('am');
	let adding = $state(false);

	const ingredients = $derived(
		!product ? [] : Array.isArray(product.ingredients) ? product.ingredients : String(product.ingredients ?? '').split(',').map((s) => s.trim()).filter(Boolean)
	);
	const inRoutine = $derived(!!product && !!routine && [...routine.am, ...routine.pm].some((s) => s.product_id === product!.id));

	// Load routine, conflicts and dupes whenever a product is shown.
	$effect(() => {
		const p = product;
		if (!open || !p) return;
		showIngredients = false;
		conflicts = null;
		dupes = null;
		slot = p.category === 'sunscreen' ? 'am' : ['treatment', 'exfoliant'].includes(p.category) ? 'pm' : 'am';
		(async () => {
			try {
				routine = await api.get<SkinRoutine>('/skincare/routine');
			} catch {
				routine = null;
			}
			const stepNames = [...(routine?.am ?? []), ...(routine?.pm ?? [])].filter((s) => s.product_id !== p.id).map((s) => s.name);
			if (stepNames.length) {
				api
					.post<{ conflicts: Conflict[] }>('/skincare/check-conflicts', { ingredients: stepNames.slice(0, 50), product_ids: [p.id] })
					.then((r) => product?.id === p.id && (conflicts = (r.conflicts ?? []).filter((c) => c.a.includes(p.name) || c.b.includes(p.name))))
					.catch(() => (conflicts = []));
			} else {
				conflicts = [];
			}
		})();
		api
			.get<(Product & { similarity?: number })[]>(`/skincare/products/${p.id}/dupes`)
			.then((d) => product?.id === p.id && (dupes = (d ?? []).slice(0, 4)))
			.catch(() => (dupes = []));
	});

	async function addToRoutine() {
		if (!product || !routine) return;
		adding = true;
		const p = product;
		const name = [p.brand, p.name].filter(Boolean).join(' ');
		let instructions = '';
		let frequency: Frequency = 'daily';
		try {
			const h = await api.post<{ instructions: string; frequency: Frequency }>('/skincare/steps/howto', {
				name,
				category: p.category,
				slot,
				product_id: p.id
			});
			instructions = h.instructions;
			frequency = h.frequency;
		} catch {
			/* add without instructions; the user can generate them later */
		}
		try {
			const steps: RoutineStep[] = [
				...routine[slot],
				{ order: routine[slot].length + 1, category: p.category, name, product_id: p.id, instructions, frequency, rx_accepted: p.rx || undefined }
			];
			await api.put(`/skincare/routine/${slot}`, { steps });
			routine = { ...routine, [slot]: steps };
			toast.success(t('me.skin.catalog.added', { slot: t(`me.skin.${slot}`) }));
		} catch {
			toast.error(t('common.error'));
		} finally {
			adding = false;
		}
	}
</script>

<BottomSheet bind:open title={product?.name ?? ''} description={product?.brand || undefined}>
	{#if product}
		<div class="flex flex-col gap-5 pb-1">
			{#if product.rx}
				<p class="flex gap-2 rounded-2xl bg-negative/10 px-4 py-3 text-[13px] leading-snug">
					<CircleAlert size={17} class="mt-0.5 shrink-0 text-negative" />
					<span><span class="font-semibold">{t('me.skin.catalog.rx_title')}</span> <span class="text-muted">{t('me.skin.catalog.rx_note')}</span></span>
				</p>
			{/if}
			<div class="flex flex-wrap gap-1.5">
				<Badge tone="neutral" dot={false}>{tOr(`me.skin.cat.${product.category}`, product.category)}</Badge>
				{#if product.price_tier}<Badge tone="neutral" dot={false}>{tOr(`me.skin.price.${product.price_tier}`, product.price_tier)}</Badge>{/if}
			</div>
			{#if product.description}<p class="text-[14px] leading-relaxed text-muted">{product.description}</p>{/if}

			{#if product.actives?.length}
				<section>
					<h3 class="mb-2 text-[13px] font-semibold text-muted">{t('me.skin.catalog.actives')}</h3>
					<div class="flex flex-wrap gap-1.5">
						{#each product.actives as a (a)}<span class="rounded-full bg-surface-2 px-3 py-1 text-[13px] font-medium">{a}</span>{/each}
					</div>
				</section>
			{/if}

			{#if ingredients.length}
				<section>
					<button type="button" class="text-[13px] font-semibold text-muted underline-offset-2 hover:underline" onclick={() => (showIngredients = !showIngredients)}>
						{t(showIngredients ? 'me.skin.catalog.hide_ingredients' : 'me.skin.catalog.show_ingredients', { n: ingredients.length })}
					</button>
					{#if showIngredients}<p class="mt-2 text-[13px] leading-relaxed text-muted">{ingredients.join(', ')}</p>{/if}
				</section>
			{/if}

			<section>
				<h3 class="mb-2 text-[13px] font-semibold text-muted">{t('me.skin.catalog.with_routine')}</h3>
				{#if conflicts === null}
					<div class="h-12 animate-pulse rounded-2xl bg-surface-2"></div>
				{:else if conflicts.length === 0}
					<p class="flex items-center gap-2 rounded-2xl bg-surface-2 px-4 py-3 text-[14px]"><CircleCheck size={18} class="shrink-0 text-positive" />{t('me.skin.catalog.no_conflicts')}</p>
				{:else}
					<ul class="flex flex-col gap-2">
						{#each conflicts as c (c.a + c.b)}
							<li class="flex gap-2 rounded-2xl bg-warning/10 px-4 py-3 text-[13px] leading-snug">
								<CircleAlert size={17} class="mt-0.5 shrink-0 text-warning" />
								<span><span class="font-semibold">{c.a} + {c.b}.</span> <span class="text-muted">{c.advice}</span></span>
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			{#if dupes && dupes.length}
				<section>
					<h3 class="mb-2 text-[13px] font-semibold text-muted">{t('me.skin.catalog.similar')}</h3>
					<ul class="flex flex-col divide-y divide-border overflow-hidden rounded-2xl bg-surface-2">
						{#each dupes as d (d.id)}
							<li>
								<button type="button" class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left active:bg-surface-3" onclick={() => (product = d)}>
									<span class="min-w-0">
										<span class="block truncate text-[14px] font-medium">{d.name}</span>
										<span class="block text-[12px] text-muted">{tOr(`me.skin.cat.${d.category}`, d.category)}{d.price_tier ? ` · ${tOr(`me.skin.price.${d.price_tier}`, d.price_tier)}` : ''}</span>
									</span>
									{#if d.similarity}<span class="num shrink-0 text-[12px] text-muted">{Math.round(d.similarity * 100)}%</span>{/if}
								</button>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
		</div>
	{/if}
	{#snippet footer()}
		{#if product && routine}
			{#if inRoutine}
				<Button variant="secondary" block href="/me/skin">{t('me.skin.catalog.in_routine')}</Button>
			{:else}
				<div class="flex flex-col gap-2">
					<SegmentedControl size="sm" label={t('me.skin.routine')} options={[{ value: 'am', label: t('me.skin.am') }, { value: 'pm', label: t('me.skin.pm') }]} bind:value={slot} />
					<Button block loading={adding} onclick={addToRoutine}>{adding ? t('me.skin.catalog.adding') : t('me.skin.catalog.add')}</Button>
				</div>
			{/if}
		{/if}
	{/snippet}
</BottomSheet>
