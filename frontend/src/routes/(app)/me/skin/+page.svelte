<script lang="ts">
	import { goto } from '$app/navigation';
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import { page } from '$app/state';
	import { Droplet, Droplets, FlaskConical, ScanLine, Search } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import RoutineEditor from '#lib/components/me/skin/RoutineEditor.svelte';
	import ConflictChecker from '#lib/components/me/skin/ConflictChecker.svelte';
	import ProductScanner from '#lib/components/me/skin/ProductScanner.svelte';
	import ProductSearch from '#lib/components/me/skin/ProductSearch.svelte';
	import SkinLogs from '#lib/components/me/skin/SkinLogs.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import type { Product, SkinRoutine } from '#lib/api/types.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	const routine = resource(() => api.get<SkinRoutine>('/skincare/routine'));
	$effect(() => {
		routine.load();
	});
	const r = $derived(routine.data);

	const hour = new Date().getHours();
	let slot = $state<'am' | 'pm'>(hour >= 15 || hour < 4 ? 'pm' : 'am');

	let scanOpen = $state(page.url.searchParams.get('scan') === '1');
	let logOpen = $state(page.url.searchParams.get('log') === '1');
	let conflictsOpen = $state(false);
	let productsOpen = $state(false);
	let dupesFor = $state<Product | null>(null);

	const gen = new JobRunner<unknown>();
	let genOpen = $state(false);
	async function generate() {
		genOpen = true;
		await gen.run(() => api.post('/skincare/routine/generate'));
		if (gen.status === 'done') {
			genOpen = false;
			gen.reset();
			toast.success(t('me.skin.routine_ready'));
			routine.load();
		}
	}
	const genStages = $derived([
		{ key: 'profile', label: t('me.skin.gen_stage_profile') },
		{ key: 'products', label: t('me.skin.gen_stage_products') },
		{ key: 'routine', label: t('me.skin.gen_stage_routine') }
	]);

	function findDupes(p: Product) {
		scanOpen = false;
		dupesFor = p;
		productsOpen = true;
	}

	const tools = [
		{ key: 'scan', icon: ScanLine, open: () => (scanOpen = true) },
		{ key: 'conflicts', icon: FlaskConical, open: () => (conflictsOpen = true) },
		{ key: 'products', icon: Search, open: () => goto('/me/skin/catalog') }
	];
</script>

<Header title={t('me.skin.title')} back="/me">
	{#snippet actions()}
		{#if r}
			<IconButton label={t('me.skin.regenerate')} onclick={generate}><AiSparkle size={18} /></IconButton>
		{/if}
	{/snippet}
</Header>

<div class="flex flex-col gap-6">
	{#if routine.initial}
		<Skeleton class="h-11 w-full" rounded="rounded-full" />
		<Skeleton class="h-56 w-full" rounded="rounded-[22px]" />
	{:else if routine.notFound}
		<EmptyState icon={Droplets} title={t('me.skin.no_routine')} body={t('me.skin.no_routine_body')} class="rounded-[var(--radius-card)] bg-surface">
			{#snippet action()}
				<Button onclick={generate}><AiSparkle size={16} />{t('me.skin.generate')}</Button>
			{/snippet}
		</EmptyState>
	{:else if routine.error}
		<ErrorState error={routine.error} onretry={() => routine.load()} />
	{:else if r}
		<section class="flex flex-col gap-3">
			<div class="flex flex-wrap items-center gap-2">
				{#if r.skin_type}<Badge tone="trend">{t('me.skin.type', { type: tOr(`me.skin.type.${r.skin_type}`, r.skin_type) })}</Badge>{/if}
				{#each r.concerns ?? [] as c (c)}<Badge tone="neutral" dot={false}>{tOr(`me.skin.concern.${c}`, c)}</Badge>{/each}
			</div>
			<SegmentedControl
				label={t('me.skin.routine')}
				options={[
					{ value: 'am', label: t('me.skin.am') },
					{ value: 'pm', label: t('me.skin.pm') }
				]}
				bind:value={slot}
			/>
			{#key slot}
				<RoutineEditor
					{slot}
					steps={r[slot] ?? []}
					onsaved={(steps) => routine.set({ ...r, [slot]: steps })}
				/>
			{/key}
		</section>
	{/if}

	<section>
		<h2 class="mb-2 px-1 text-[17px] font-semibold">{t('me.skin.tools')}</h2>
		<div class="grid grid-cols-3 gap-2">
			{#each tools as tool (tool.key)}
				{@const Icon = tool.icon}
				<button
					type="button"
					class="flex min-h-24 flex-col justify-between rounded-[20px] bg-surface p-3 text-left active:bg-surface-2"
					onclick={tool.open}
				>
					<Icon size={20} />
					<span class="text-[13px] leading-tight font-semibold">{t(`me.skin.tool_${tool.key}`)}</span>
				</button>
			{/each}
		</div>
	</section>

	<SkinLogs bind:addOpen={logOpen} />
</div>

<ProductScanner bind:open={scanOpen} onfinddupes={findDupes} />
<ConflictChecker bind:open={conflictsOpen} />
<ProductSearch bind:open={productsOpen} initial={dupesFor} />

<BottomSheet bind:open={genOpen} title={t('me.skin.generate')} dismissible={gen.status !== 'running'}>
	<div class="py-2"><JobProgress job={gen} stages={genStages} onretry={generate} /></div>
</BottomSheet>
