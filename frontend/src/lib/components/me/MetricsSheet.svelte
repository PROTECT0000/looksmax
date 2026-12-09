<script lang="ts">
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import DateField from '#lib/components/ui/DateField.svelte';
	import { api } from '#lib/api/client.js';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { isoDate } from '#lib/util/date.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let { open = $bindable(false), onsaved }: { open?: boolean; onsaved?: () => void } = $props();

	let date = $state(isoDate());
	let weight = $state('');
	let bodyFat = $state('');
	let waist = $state('');
	let neck = $state('');
	let saving = $state(false);

	const n = (s: string) => {
		const v = Number(String(s).replace(',', '.'));
		return s !== '' && Number.isFinite(v) && v > 0 ? v : undefined;
	};
	const any = $derived([weight, bodyFat, waist, neck].some((s) => n(s) !== undefined));

	async function save(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		try {
			await api.post('/progress/metrics', { date, weight_kg: n(weight), body_fat_pct: n(bodyFat), waist_cm: n(waist), neck_cm: n(neck) });
			toast.success(t('common.saved'));
			weight = bodyFat = waist = neck = '';
			open = false;
			onsaved?.();
		} catch {
			toast.error(t('common.error'));
		} finally {
			saving = false;
		}
	}
</script>

<BottomSheet bind:open title={t('me.progress.add_metrics')}>
	<form class="flex flex-col gap-4 pt-2" onsubmit={save}>
		<FormField label={t('me.progress.date')} id="m-date">
			<DateField id="m-date" label={t('me.progress.date')} bind:value={date} min="2015-01-01" max={isoDate()} mode="inline" />
		</FormField>
		<div class="grid grid-cols-2 gap-3">
			<FormField label="{t('me.progress.weight')} ({t('unit.kg')})" id="m-weight">
				<input id="m-weight" class="field num" inputmode="decimal" bind:value={weight} placeholder="72.4" />
			</FormField>
			<FormField label="{t('me.progress.body_fat')} (%)" id="m-bf">
				<input id="m-bf" class="field num" inputmode="decimal" bind:value={bodyFat} placeholder="18" />
			</FormField>
			<FormField label="{t('me.progress.waist')} ({t('unit.cm')})" id="m-waist">
				<input id="m-waist" class="field num" inputmode="decimal" bind:value={waist} placeholder="82" />
			</FormField>
			<FormField label="{t('me.progress.neck')} ({t('unit.cm')})" id="m-neck">
				<input id="m-neck" class="field num" inputmode="decimal" bind:value={neck} placeholder="38" />
			</FormField>
		</div>
		<Button type="submit" block loading={saving} disabled={!any}>{t('common.save')}</Button>
	</form>
</BottomSheet>
