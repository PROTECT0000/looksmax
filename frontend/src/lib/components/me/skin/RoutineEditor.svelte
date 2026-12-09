<script lang="ts">
	// AM or PM routine steps with an edit mode: hold-and-drag to reorder, edit in a sheet, add, remove → PUT /skincare/routine/{slot}.
	import { CircleAlert, Pencil, Plus, Trash2 } from '@lucide/svelte';
	import SortableList from '#lib/components/ui/SortableList.svelte';
	import Combobox from '#lib/components/ui/Combobox.svelte';
	import StepNameInput, { type Picked } from './StepNameInput.svelte';
	import AiSparkle from '#lib/components/brand/AiSparkle.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import ChoiceChips from '#lib/components/ui/ChoiceChips.svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import { api } from '#lib/api/client.js';
	import type { Frequency, RoutineStep } from '#lib/api/types.js';
	import { t, tOr } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { slot, steps, onsaved }: { slot: 'am' | 'pm'; steps: RoutineStep[]; onsaved?: (steps: RoutineStep[]) => void } = $props();

	let editing = $state(false);
	// Draft rows carry a client-only key so reordering keeps each row's identity.
	type DraftStep = RoutineStep & { _k: string };
	let draft = $state<DraftStep[]>([]);
	let saving = $state(false);
	const view = $derived(editing ? draft : [...steps].sort((a, b) => a.order - b.order));
	const newKey = () => crypto.randomUUID();

	function startEdit() {
		draft = [...steps].sort((a, b) => a.order - b.order).map((s) => ({ ...s, _k: newKey() }));
		editing = true;
	}
	async function save() {
		saving = true;
		const payload: RoutineStep[] = draft.map(({ _k, ...s }, i) => ({ ...s, order: i + 1 }));
		try {
			await api.put(`/skincare/routine/${slot}`, { steps: payload });
			editing = false;
			toast.success(t('me.skin.routine_saved'));
			onsaved?.(payload);
		} catch {
			toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}

	// Prescription steps suggested by the generator stay pending until the user agrees (or removes them).
	let rxBusy = $state(false);
	async function decideRx(i: number, accept: boolean) {
		rxBusy = true;
		const sorted = [...steps].sort((a, b) => a.order - b.order);
		const next = (accept ? sorted.map((s, k) => (k === i ? { ...s, rx_accepted: true } : s)) : sorted.filter((_, k) => k !== i)).map((s, k) => ({
			...s,
			order: k + 1
		}));
		try {
			await api.put(`/skincare/routine/${slot}`, { steps: next });
			onsaved?.(next);
			if (!accept) toast.success(t('me.skin.rx.removed'));
		} catch {
			toast.error(t('common.error'));
		} finally {
			rxBusy = false;
		}
	}

	// Step sheet
	let sheetOpen = $state(false);
	let editIdx = $state<number | null>(null);
	let fName = $state('');
	let fCategory = $state('');
	let fInstructions = $state('');
	let fFrequency = $state<Frequency | null>('daily');
	let fProductId = $state<string | null>(null);
	let howtoLoading = $state(false);
	let howtoNotes = $state<{ cautions: string[]; conflicts: { a: string; b: string; severity: string; advice: string }[] } | null>(null);
	function openStep(i: number | null) {
		editIdx = i;
		const s = i !== null ? draft[i] : null;
		fProductId = s?.product_id ?? null;
		howtoNotes = null;
		fName = s?.name ?? '';
		fCategory = s?.category ?? '';
		fInstructions = s?.instructions ?? '';
		fFrequency = s?.frequency ?? 'daily';
		sheetOpen = true;
	}
	function commitStep(e: SubmitEvent) {
		e.preventDefault();
		const step: DraftStep = {
			_k: editIdx !== null ? draft[editIdx]._k : newKey(),
			order: 0,
			name: fName.trim(),
			category: fCategory.trim(),
			instructions: fInstructions.trim(),
			frequency: fFrequency ?? 'daily',
			product_id: fProductId
		};
		draft = editIdx !== null ? draft.map((s, i) => (i === editIdx ? step : s)) : [...draft, step];
		sheetOpen = false;
	}
	const freqs: Frequency[] = ['daily', '2-3x_week', 'weekly'];
	const categories = ['cleanser', 'toner', 'serum', 'treatment', 'exfoliant', 'moisturizer', 'sunscreen', 'other'];

	function picked(p: Picked) {
		fCategory = p.category;
		fProductId = p.product_id;
		howtoNotes = null;
	}

	// Ask the AI for how-to-use instructions for the typed/selected product or active.
	async function generateHowto() {
		howtoLoading = true;
		try {
			const res = await api.post<{
				instructions: string;
				frequency: Frequency;
				cautions: string[];
				conflicts: { a: string; b: string; severity: string; advice: string }[];
			}>('/skincare/steps/howto', {
				name: fName.trim(),
				category: categories.includes(fCategory.trim()) ? fCategory.trim() : '',
				slot,
				product_id: fProductId
			});
			fInstructions = res.instructions;
			fFrequency = res.frequency;
			howtoNotes = res.cautions.length || res.conflicts.length ? { cautions: res.cautions, conflicts: res.conflicts } : null;
		} catch {
			toast.error(t('common.error'));
		} finally {
			howtoLoading = false;
		}
	}
</script>

{#if view.length === 0 && !editing}
	<EmptyState title={t('me.skin.no_steps')} body={t('me.skin.no_steps_body')}>
		{#snippet action()}
			<Button variant="secondary" size="sm" onclick={startEdit}><Plus size={16} />{t('me.skin.add_step')}</Button>
		{/snippet}
	</EmptyState>
{:else}
	{#snippet stepBody(s: RoutineStep, i: number)}
		<span class="num grid size-8 shrink-0 place-items-center rounded-full bg-surface-2 text-[13px] font-semibold">{i + 1}</span>
		<div class="min-w-0 flex-1">
			<p class="text-xs font-medium text-muted">{tOr(`me.skin.cat.${s.category}`, s.category)}</p>
			<p class="text-[15px] leading-snug font-semibold">{s.name}</p>
			{#if s.rx}<p class="text-[12px] font-semibold text-negative">{t('me.skin.catalog.rx')}</p>{/if}
			{#if s.instructions && !editing}<p class="mt-1 text-[13px] leading-relaxed text-muted">{s.instructions}</p>{/if}
			{#if s.frequency !== 'daily'}<Badge tone="neutral" class="mt-2">{t(`me.skin.freq.${s.frequency}`)}</Badge>{/if}
		</div>
	{/snippet}

	{#if editing}
		{#if draft.length > 1}
			<p class="mb-2 text-[12px] font-medium tracking-wide text-subtle uppercase">{t('common.reorder.visible_hint')}</p>
		{/if}
		<SortableList
			items={draft}
			key={(s) => s._k}
			label={(s) => s.name}
			onreorder={(next) => (draft = next)}
			gap={8}
			itemClass="rounded-[20px] bg-surface py-2 pr-2"
		>
			{#snippet row(s, { index })}
				<div class="flex items-center gap-3">
					{@render stepBody(s, index)}
					<div class="flex shrink-0">
						<button type="button" class="grid size-11 place-items-center rounded-full text-muted" aria-label={t('common.edit')} onclick={() => openStep(index)}><Pencil size={16} /></button>
						<button type="button" class="grid size-11 place-items-center rounded-full text-negative" aria-label={t('common.remove')} onclick={() => (draft = draft.filter((_, k) => k !== index))}><Trash2 size={16} /></button>
					</div>
				</div>
			{/snippet}
		</SortableList>
	{:else}
		<ol class="flex flex-col gap-2">
			{#each view as s, i (`${s.order}-${s.name}`)}
				<li class="flex flex-col gap-3 rounded-[20px] bg-surface p-4">
					<div class="flex items-start gap-3">{@render stepBody(s, i)}</div>
					{#if s.rx && !s.rx_accepted}
						<div class="rounded-2xl bg-negative/10 p-3">
							<p class="flex gap-2 text-[13px] leading-snug">
								<CircleAlert size={17} class="mt-0.5 shrink-0 text-negative" />
								<span><span class="font-semibold">{t('me.skin.catalog.rx_title')}</span> <span class="text-muted">{t('me.skin.rx.ask')}</span></span>
							</p>
							<div class="mt-3 flex gap-2">
								<Button variant="secondary" size="sm" class="flex-1" disabled={rxBusy} onclick={() => decideRx(i, false)}>{t('me.skin.rx.decline')}</Button>
								<Button size="sm" class="flex-1" disabled={rxBusy} onclick={() => decideRx(i, true)}>{t('me.skin.rx.accept')}</Button>
							</div>
						</div>
					{/if}
				</li>
			{/each}
		</ol>
	{/if}
{/if}

<div class="mt-3 flex gap-2">
	{#if editing}
		<Button variant="secondary" class="flex-1" onclick={() => openStep(null)}><Plus size={16} />{t('me.skin.add_step')}</Button>
		<Button class="flex-1" loading={saving} onclick={save}>{t('common.save')}</Button>
	{:else if view.length}
		<Button variant="secondary" block onclick={startEdit}><Pencil size={16} />{t('me.skin.edit_routine')}</Button>
	{/if}
</div>
{#if editing}
	<Button variant="ghost" block class="mt-1" onclick={() => (editing = false)}>{t('common.cancel')}</Button>
{/if}

<BottomSheet bind:open={sheetOpen} title={t(editIdx === null ? 'me.skin.add_step' : 'me.skin.edit_step')}>
	<form class="flex flex-col gap-4 pt-2" onsubmit={commitStep}>
		<FormField label={t('me.skin.step_name')} id="step-name">
			<StepNameInput id="step-name" bind:value={fName} onpick={picked} />
		</FormField>
		<FormField label={t('me.skin.step_category')} id="step-cat">
			<Combobox
				id="step-cat"
				bind:value={fCategory}
				options={categories.map((c) => ({ value: c, label: tOr(`me.skin.cat.${c}`, c) }))}
				placeholder={t('me.skin.step_category_placeholder')}
				required
			/>
		</FormField>
		<FormField label={t('me.skin.step_instructions')} id="step-ins">
			<textarea id="step-ins" class="field" rows="3" bind:value={fInstructions}></textarea>
			<Button type="button" variant="secondary" size="sm" class="mt-2 self-start" loading={howtoLoading} disabled={!fName.trim()} onclick={generateHowto}>
				{#if !howtoLoading}<AiSparkle size={15} />{/if}{t('me.skin.howto_ai')}
			</Button>
			{#if howtoNotes}
				<ul class="mt-2 flex flex-col gap-1.5 rounded-2xl bg-warning/10 p-3 text-[13px] leading-snug">
					{#each howtoNotes.conflicts as c (c.a + c.b)}
						<li class="text-text"><span class="font-semibold text-warning">{c.a} + {c.b}:</span> {c.advice}</li>
					{/each}
					{#each howtoNotes.cautions as note (note)}
						<li class="text-muted">• {note}</li>
					{/each}
				</ul>
			{/if}
		</FormField>
		<FormField label={t('me.skin.step_frequency')}>
			<ChoiceChips label={t('me.skin.step_frequency')} size="sm" options={freqs.map((f) => ({ value: f, label: t(`me.skin.freq.${f}`) }))} bind:value={fFrequency} />
		</FormField>
		<Button type="submit" block disabled={!fName.trim() || !fCategory.trim()}>{t('common.done')}</Button>
	</form>
</BottomSheet>
