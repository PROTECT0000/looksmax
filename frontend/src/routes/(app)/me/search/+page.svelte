<script lang="ts">
	import { Droplet, Dumbbell, MessageCircle, NotebookPen, Search, Utensils } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import { api } from '#lib/api/client.js';
	import type { SearchHit } from '#lib/api/types.js';
	import { fmtDate, t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';

	const allKinds = ['food_log', 'skin_log', 'workout', 'note', 'chat'];
	const icons = { food_log: Utensils, skin_log: Droplet, workout: Dumbbell, note: NotebookPen, chat: MessageCircle } as const;

	let q = $state('');
	let kinds = $state<string[]>([]);
	let results = $state<SearchHit[] | null>(null);
	let loading = $state(false);
	let error = $state<unknown>(null);
	let seq = 0;

	async function run() {
		const query = q.trim();
		if (query.length < 2) {
			results = null;
			return;
		}
		const id = ++seq;
		loading = true;
		error = null;
		try {
			const r = await api.get<SearchHit[]>('/search', { query: { q: query, kinds: kinds.length ? kinds.join(',') : undefined } });
			if (id === seq) results = r ?? [];
		} catch (e) {
			if (id === seq) error = e;
		} finally {
			if (id === seq) loading = false;
		}
	}
	const debounced = debounce(run, 350);
	const examples = ['me.search.example1', 'me.search.example2', 'me.search.example3'];
</script>

<Header title={t('me.search.title')} subtitle={t('me.search.subtitle')} back="/me" />

<form
	class="relative mb-3"
	role="search"
	onsubmit={(e) => {
		e.preventDefault();
		debounced.cancel();
		run();
	}}
>
	<Search size={18} class="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-muted" />
	<input
		class="field pl-11"
		type="search"
		placeholder={t('me.search.placeholder')}
		aria-label={t('me.search.placeholder')}
		bind:value={q}
		oninput={debounced}
		enterkeyhint="search"
	/>
</form>
<ChoiceChips
	multiple
	size="sm"
	label={t('me.search.filter')}
	options={allKinds.map((k) => ({ value: k, label: t(`me.search.kind.${k}`) }))}
	bind:values={kinds}
	onchange={run}
	class="mb-5"
/>

{#if loading && !results}
	<div class="flex flex-col gap-2">
		{#each [0, 1, 2] as i (i)}<Skeleton class="h-20 w-full" rounded="rounded-2xl" />{/each}
	</div>
{:else if error}
	<ErrorState {error} onretry={run} />
{:else if results === null}
	<div class="flex flex-col gap-2">
		<p class="px-1 text-[13px] font-medium text-muted">{t('me.search.try')}</p>
		{#each examples as key (key)}
			<button
				type="button"
				class="min-h-12 rounded-2xl bg-surface px-4 py-3 text-left text-[15px] active:bg-surface-2"
				onclick={() => {
					q = t(key);
					run();
				}}>{t(key)}</button
			>
		{/each}
	</div>
{:else if results.length === 0}
	<EmptyState icon={Search} title={t('me.search.no_results')} body={t('me.search.no_results_body')} />
{:else}
	<ul class="flex flex-col gap-2 transition-opacity {loading ? 'opacity-60' : ''}">
		{#each results as r (r.kind + r.source_id)}
			{@const Icon = icons[r.kind as keyof typeof icons] ?? NotebookPen}
			<li class="flex gap-3 rounded-2xl bg-surface p-4">
				<span class="grid size-9 shrink-0 place-items-center rounded-full bg-surface-2"><Icon size={17} /></span>
				<div class="min-w-0 flex-1">
					<p class="flex items-center gap-2 text-xs text-muted">
						<span>{tOr(`me.search.kind.${r.kind}`, r.kind)}</span>
						<span aria-hidden="true">·</span>
						<span>{fmtDate(r.occurred_at, { day: 'numeric', month: 'short', year: 'numeric' })}</span>
					</p>
					<p class="mt-1 text-[15px] leading-snug">{r.snippet}</p>
				</div>
			</li>
		{/each}
	</ul>
{/if}
