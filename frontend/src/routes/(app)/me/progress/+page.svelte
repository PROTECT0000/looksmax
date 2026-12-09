<script lang="ts">
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { Camera, Check, Images, Plus, ScanFace } from '@lucide/svelte';
	import Header from '#lib/components/ui/Header.svelte';
	import IconButton from '#lib/components/ui/IconButton.svelte';
	import Skeleton from '#lib/components/ui/Skeleton.svelte';
	import ErrorState from '#lib/components/ui/ErrorState.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import StatTile from '#lib/components/ui/StatTile.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import PhotoCapture from '#lib/components/ui/PhotoCapture.svelte';
	import JobProgress from '#lib/components/ui/JobProgress.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import TrendChart from '#lib/components/charts/TrendChart.svelte';
	import { rollingBand } from '#lib/components/charts/util.js';
	import CompareSlider from '#lib/components/me/CompareSlider.svelte';
	import MetricsSheet from '#lib/components/me/MetricsSheet.svelte';
	import ScoreGrid from '#lib/components/me/ScoreGrid.svelte';
	import { api } from '#lib/api/client.js';
	import { resource } from '#lib/api/resource.svelte.js';
	import { JobRunner } from '#lib/api/job.svelte.js';
	import type { Analysis, AnalysisCompare, Annotation, ProgressOverview } from '#lib/api/types.js';
	import { fmtDate, t } from '#lib/i18n/i18n.svelte.js';
	import type { RangeKey } from '#lib/util/date.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	const overview = resource(() => api.get<ProgressOverview>('/progress/overview'));
	$effect(() => {
		overview.load();
	});
	const o = $derived(overview.data);

	// Photos, oldest first. Compare only ever pairs photos of the same angle (front with front, side with side).
	type Angle = 'front' | 'side' | 'angle45';
	const angleOf = (kind: string | undefined): Angle | null =>
		kind === 'face_front' || kind === 'progress' ? 'front' : kind === 'face_side' ? 'side' : kind === 'face_45' ? 'angle45' : null;
	const allPhotos = $derived([...(o?.photos ?? [])].sort((a, b) => (a.taken_at ?? '').localeCompare(b.taken_at ?? '')));
	const angles = $derived((['front', 'side', 'angle45'] as Angle[]).filter((a) => allPhotos.some((p) => angleOf(p.kind) === a)));
	let angle = $state<Angle>('front');
	$effect(() => {
		if (angles.length && !angles.includes(angle)) angle = angles[0];
	});
	const photos = $derived(allPhotos.filter((p) => angleOf(p.kind) === angle));
	let beforeId = $state<string | null>(null);
	let afterId = $state<string | null>(null);
	let pickSlot = $state<'before' | 'after'>('after');
	$effect(() => {
		if (photos.length >= 2) {
			if (!photos.some((p) => p.id === beforeId)) beforeId = photos[0].id;
			if (!photos.some((p) => p.id === afterId) || afterId === beforeId) afterId = photos[photos.length - 1].id;
		}
	});
	const before = $derived(photos.find((p) => p.id === beforeId) ?? null);
	const after = $derived(photos.find((p) => p.id === afterId) ?? null);

	// Thirds lines per photo id, gathered from recent analyses.
	let thirdsByPhoto = $state<Record<string, Annotation[]>>({});
	$effect(() => {
		const list = [...(o?.analyses ?? [])].sort((a, b) => b.created_at.localeCompare(a.created_at)).slice(0, 6);
		if (!list.length) return;
		Promise.allSettled(list.map((a) => api.get<Analysis>(`/analyses/${a.id}`))).then((res) => {
			const map: Record<string, Annotation[]> = {};
			for (const r of res) {
				if (r.status !== 'fulfilled' || !r.value?.annotations) continue;
				for (const [pid, anns] of Object.entries(r.value.annotations)) {
					const lines = (anns ?? []).filter((x) => x.category === 'thirds');
					if (lines.length && !map[pid]) map[pid] = lines;
				}
			}
			thirdsByPhoto = map;
		});
	});

	// Weight trend
	let range = $state<RangeKey>('3m');
	const weightPoints = $derived(
		rollingBand(
			(o?.metrics ?? [])
				.filter((m) => m.weight_kg !== null || m.trend_kg !== null)
				.map((m) => ({ date: m.date, value: m.weight_kg, trend: m.trend_kg }))
		)
	);
	function latestOf(key: 'trend_kg' | 'weight_kg' | 'body_fat_pct' | 'waist_cm') {
		const list = (o?.metrics ?? []).filter((m) => typeof m[key] === 'number');
		if (!list.length) return { value: null, delta: null };
		const last = list[list.length - 1][key] as number;
		const first = list[0][key] as number;
		return { value: last, delta: list.length > 1 ? last - first : null };
	}
	const weight = $derived(latestOf(o?.metrics.some((m) => m.trend_kg !== null) ? 'trend_kg' : 'weight_kg'));
	const bodyFat = $derived(latestOf('body_fat_pct'));
	const waist = $derived(latestOf('waist_cm'));

	// Strength
	let exerciseId = $state<string | null>(null);
	$effect(() => {
		if (o?.strength.length && !o.strength.some((s) => s.exercise.id === exerciseId)) exerciseId = o.strength[0].exercise.id;
	});
	const strength = $derived(o?.strength.find((s) => s.exercise.id === exerciseId) ?? null);
	let strengthRange = $state<RangeKey>('3m');

	// Score comparison: oldest vs newest analysis.
	const scored = $derived([...(o?.analyses ?? [])].filter((a) => a.scores).sort((a, b) => a.created_at.localeCompare(b.created_at)));
	let compare = $state<AnalysisCompare | null>(null);
	$effect(() => {
		if (scored.length < 2) return;
		const a = scored[0].id;
		const b = scored[scored.length - 1].id;
		api
			.get<AnalysisCompare>('/analyses/compare', { query: { a, b } })
			.then((r) => (compare = r))
			.catch(() => (compare = null));
	});

	// Sheets
	let metricsOpen = $state(false);
	let photoOpen = $state(page.url.searchParams.get('capture') === '1');
	let reanalyzeOpen = $state(false);
	let selected = $state<string[]>([]);
	const job = new JobRunner<{ analysis_id?: string; reason?: string }>();
	let rejected = $state('');

	function openReanalyze() {
		selected = after ? [after.id] : photos.length ? [photos[photos.length - 1].id] : [];
		rejected = '';
		job.reset();
		reanalyzeOpen = true;
	}
	function toggleSel(id: string) {
		selected = selected.includes(id) ? selected.filter((x) => x !== id) : selected.length >= 3 ? selected : [...selected, id];
	}
	async function reanalyze() {
		const r = await job.run(() => api.post('/progress/reanalyze', { photo_ids: selected }));
		if (r?.analysis_id) {
			reanalyzeOpen = false;
			goto(`/me/analysis/${r.analysis_id}`);
		} else if (r) {
			rejected = r.reason || t('me.progress.rejected');
		}
	}
	const stages = $derived([
		{ key: 'quality', label: t('me.progress.stage_quality') },
		{ key: 'analyzing_face', label: t('me.progress.stage_analyzing') },
		{ key: 'scoring', label: t('me.progress.stage_scoring') }
	]);

	function onPhoto() {
		toast.success(t('me.progress.photo_saved'));
		photoOpen = false;
		overview.load();
	}
</script>

<Header title={t('me.progress.title')} back="/me">
	{#snippet actions()}
		<IconButton label={t('me.progress.add_photo')} onclick={() => (photoOpen = true)}><Camera size={19} /></IconButton>
		<IconButton label={t('me.progress.add_metrics')} variant="inverse" onclick={() => (metricsOpen = true)}><Plus size={20} /></IconButton>
	{/snippet}
</Header>

{#if overview.initial}
	<Skeleton class="aspect-[3/4] w-full" rounded="rounded-[22px]" />
	<Skeleton class="mt-4 h-52 w-full" rounded="rounded-[22px]" />
{:else if overview.error}
	<ErrorState error={overview.error} onretry={() => overview.load()} />
{:else if o}
	<div class="flex flex-col gap-6">
		<section class="flex flex-col gap-3">
			<h2 class="px-1 text-[17px] font-semibold">{t('me.progress.photos')}</h2>
			{#if angles.length > 1}
				<SegmentedControl
					label={t('me.progress.angle')}
					options={angles.map((a) => ({ value: a, label: t(`onboarding.s7.${a}`) }))}
					bind:value={angle}
				/>
			{/if}
			{#if photos.length >= 2 && before && after}
				<CompareSlider {before} {after} beforeLines={thirdsByPhoto[before.id] ?? []} afterLines={thirdsByPhoto[after.id] ?? []} />
				<div class="flex items-center gap-2">
					<span class="text-[13px] text-muted">{t('me.progress.pick_for')}</span>
					<ChoiceChips
						size="sm"
						label={t('me.progress.pick_for')}
						options={[
							{ value: 'before', label: t('me.progress.before') },
							{ value: 'after', label: t('me.progress.after') }
						]}
						bind:value={pickSlot}
					/>
				</div>
				<div class="no-scrollbar -mx-4 flex gap-2 overflow-x-auto px-4">
					{#each photos as p (p.id)}
						{@const role = p.id === beforeId ? 'before' : p.id === afterId ? 'after' : null}
						<button
							type="button"
							class="relative size-20 shrink-0 overflow-hidden rounded-2xl {role ? 'ring-2 ring-text' : ''}"
							aria-label={t('me.progress.use_photo', { date: p.taken_at ? fmtDate(p.taken_at) : '' })}
							onclick={() => (pickSlot === 'before' ? (beforeId = p.id) : (afterId = p.id))}
						>
							<img src={p.url} alt="" class="h-full w-full object-cover" />
							{#if role}
								<span class="absolute inset-x-1 bottom-1 rounded-full bg-black/70 py-0.5 text-center text-[10px] font-semibold text-white">{t(`me.progress.${role}`)}</span>
							{/if}
						</button>
					{/each}
				</div>
			{:else if photos.length === 1}
				<div class="flex items-center gap-4 rounded-[var(--radius-card)] bg-surface p-4">
					<img src={photos[0].url} alt="" class="h-24 w-[72px] shrink-0 rounded-2xl object-cover" />
					<div class="min-w-0">
						<p class="text-[15px] font-semibold">{t('me.progress.one_photo')}</p>
						<p class="mt-1 text-[13px] leading-snug text-muted">{t('me.progress.one_photo_body')}</p>
						<Button size="sm" class="mt-3" onclick={() => (photoOpen = true)}><Camera size={16} />{t('me.progress.add_photo')}</Button>
					</div>
				</div>
			{:else}
				<EmptyState icon={Images} title={t('me.progress.no_photos')} body={t('me.progress.no_photos_body')} class="rounded-[var(--radius-card)] bg-surface">
					{#snippet action()}
						<Button onclick={() => (photoOpen = true)}><Camera size={18} />{t('me.progress.add_photo')}</Button>
					{/snippet}
				</EmptyState>
			{/if}
			{#if photos.length}
				<Button variant="secondary" block onclick={openReanalyze}><ScanFace size={18} />{t('me.progress.reanalyze')}</Button>
			{/if}
		</section>

		{#if compare}
			<section class="flex flex-col gap-3">
				<div class="px-1">
					<h2 class="text-[17px] font-semibold">{t('me.progress.score_change')}</h2>
					<p class="text-[13px] text-muted">{t('me.progress.score_change_sub', { from: fmtDate(compare.a.created_at), to: fmtDate(compare.b.created_at) })}</p>
				</div>
				<ScoreGrid scores={compare.b.scores} delta={compare.delta} tier={compare.b.result?.tier} />
			</section>
		{/if}

		<section class="rounded-[var(--radius-card)] bg-surface p-4">
			<div class="mb-4 grid grid-cols-3 gap-3">
				<StatTile label={t('me.progress.weight')} value={weight.value} digits={1} unit={t('unit.kg')} delta={weight.delta} goodDirection="none" size="sm" />
				<StatTile label={t('me.progress.body_fat')} value={bodyFat.value} digits={1} unit="%" delta={bodyFat.delta} goodDirection="down" size="sm" />
				<StatTile label={t('me.progress.waist')} value={waist.value} digits={1} unit={t('unit.cm')} delta={waist.delta} goodDirection="down" size="sm" />
			</div>
			<TrendChart
				points={weightPoints}
				label={t('me.progress.weight_trend')}
				unit={t('unit.kg')}
				color="var(--lm-trend)"
				ranges={['1m', '3m', '6m', 'all']}
				bind:range
				valueLabel={t('me.progress.scale')}
				trendLabel={t('me.progress.trend')}
			/>
		</section>

		{#if o.strength.length}
			<section class="rounded-[var(--radius-card)] bg-surface p-4">
				<h2 class="text-[17px] font-semibold">{t('me.progress.strength')}</h2>
				<p class="mb-3 text-[13px] text-muted">{t('me.progress.strength_sub')}</p>
				<ChoiceChips
					size="sm"
					label={t('me.progress.strength')}
					options={o.strength.map((s) => ({ value: s.exercise.id, label: s.exercise.name }))}
					bind:value={exerciseId}
					class="mb-4"
				/>
				{#if strength}
					<TrendChart
						points={strength.points.map((p) => ({ date: p.date, value: p.e1rm }))}
						label={t('me.progress.e1rm', { name: strength.exercise.name })}
						unit={t('unit.kg')}
						color="var(--lm-data)"
						ranges={['1m', '3m', '6m', 'all']}
						bind:range={strengthRange}
					/>
				{/if}
			</section>
		{/if}
	</div>
{/if}

<MetricsSheet bind:open={metricsOpen} onsaved={() => overview.load()} />

<BottomSheet bind:open={photoOpen} title={t('me.progress.add_photo')} description={t('me.progress.photo_hint')}>
	<PhotoCapture
		kind={angle === 'side' ? 'face_side' : angle === 'angle45' ? 'face_45' : 'progress'}
		guide={angle}
		facing="user"
		onuploaded={onPhoto}
	/>
</BottomSheet>

<BottomSheet bind:open={reanalyzeOpen} title={t('me.progress.reanalyze')} description={t('me.progress.reanalyze_hint')} dismissible={job.status !== 'running'}>
	{#if job.status === 'idle'}
		<div class="grid grid-cols-3 gap-2 pt-1">
			{#each [...photos].reverse() as p (p.id)}
				{@const on = selected.includes(p.id)}
				<button
					type="button"
					class="relative aspect-[3/4] overflow-hidden rounded-2xl {on ? 'ring-2 ring-text' : ''}"
					aria-pressed={on}
					aria-label={t('me.progress.use_photo', { date: p.taken_at ? fmtDate(p.taken_at) : '' })}
					onclick={() => toggleSel(p.id)}
				>
					<img src={p.url} alt="" class="h-full w-full object-cover" />
					{#if on}<span class="absolute top-1.5 right-1.5 grid size-6 place-items-center rounded-full bg-inverse text-inverse-text"><Check size={14} strokeWidth={3} /></span>{/if}
				</button>
			{/each}
		</div>
		<Button block class="mt-4" disabled={!selected.length} onclick={reanalyze}>{t('me.progress.run_analysis')}</Button>
	{:else if rejected}
		<EmptyState icon={ScanFace} title={t('me.progress.rejected')} body={rejected}>
			{#snippet action()}
				<Button
					variant="secondary"
					onclick={() => {
						rejected = '';
						job.reset();
					}}>{t('photo.retake')}</Button
				>
			{/snippet}
		</EmptyState>
	{:else}
		<div class="py-2">
			<JobProgress job={job as JobRunner<unknown>} {stages} onretry={reanalyze} />
		</div>
	{/if}
</BottomSheet>
