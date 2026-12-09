<script lang="ts">
	/*
	 * iOS-style three-column date wheel (day / month / year), ordered by locale
	 * (id: day month year, en: month day year). Values outside [min, max] are dimmed and unreachable.
	 */
	import WheelColumn from './WheelColumn.svelte';
	import { locale, t } from '#lib/i18n/i18n.svelte.js';

	let {
		value = $bindable(),
		min = '1920-01-01',
		max = '2100-12-31'
	}: { value: string; min?: string; max?: string } = $props();

	const parse = (s: string) => {
		const [y, m, d] = s.split('-').map(Number);
		return { y, m, d };
	};
	const iso = (y: number, m: number, d: number) => `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
	const daysIn = (y: number, m: number) => new Date(y, m, 0).getDate();

	const cur = $derived(parse(value));
	const lo = $derived(parse(min));
	const hi = $derived(parse(max));

	function set(y: number, m: number, d: number) {
		d = Math.min(d, daysIn(y, m));
		let next = iso(y, m, d);
		if (next < min) next = min;
		if (next > max) next = max;
		if (next !== value) value = next;
	}

	const monthNames = $derived(
		Array.from({ length: 12 }, (_, i) =>
			new Intl.DateTimeFormat(locale() === 'id' ? 'id-ID' : 'en-US', { month: 'long' }).format(new Date(2000, i, 1))
		)
	);

	const years = $derived(Array.from({ length: hi.y - lo.y + 1 }, (_, i) => ({ value: lo.y + i, label: String(lo.y + i) })));
	const months = $derived(
		monthNames.map((label, i) => {
			const m = i + 1;
			const disabled = iso(cur.y, m, daysIn(cur.y, m)) < min || iso(cur.y, m, 1) > max;
			return { value: m, label, disabled };
		})
	);
	const days = $derived(
		Array.from({ length: daysIn(cur.y, cur.m) }, (_, i) => {
			const d = i + 1;
			const s = iso(cur.y, cur.m, d);
			return { value: d, label: String(d), disabled: s < min || s > max };
		})
	);

	let day = $state(0);
	let month = $state(0);
	let year = $state(0);
	// Mirror value -> columns.
	$effect.pre(() => {
		day = cur.d;
		month = cur.m;
		year = cur.y;
	});
	// Columns -> value.
	$effect(() => {
		if (day && month && year && (day !== cur.d || month !== cur.m || year !== cur.y)) set(year, month, day);
	});
</script>

<div class="relative flex items-stretch gap-1 px-2" role="group" aria-label={t('common.date')}>
	<!-- Selection band behind the centered row. -->
	<div class="pointer-events-none absolute inset-x-1 top-1/2 h-9 -translate-y-1/2 rounded-xl bg-surface-2" aria-hidden="true"></div>
	{#if locale() === 'id'}
		<WheelColumn options={days} bind:value={day} label={t('common.day')} width="w-16" align="end" />
		<WheelColumn options={months} bind:value={month} label={t('common.month')} align="start" />
		<WheelColumn options={years} bind:value={year} label={t('common.year')} width="w-24" />
	{:else}
		<WheelColumn options={months} bind:value={month} label={t('common.month')} align="end" />
		<WheelColumn options={days} bind:value={day} label={t('common.day')} width="w-16" />
		<WheelColumn options={years} bind:value={year} label={t('common.year')} width="w-24" align="start" />
	{/if}
</div>
