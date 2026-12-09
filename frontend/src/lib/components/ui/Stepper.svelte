<script lang="ts">
	// Big +/- number input for reps and weight. Hold a button to repeat; the center value is editable.
	import { Minus, Plus } from '@lucide/svelte';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { haptic } from '#lib/util/haptics.js';

	let {
		value = $bindable(0),
		step = 1,
		min = 0,
		max = 9999,
		digits = 0,
		unit = '',
		label,
		onchange
	}: {
		value?: number;
		step?: number;
		min?: number;
		max?: number;
		digits?: number;
		unit?: string;
		label: string;
		onchange?: (v: number) => void;
	} = $props();

	let editing = $state(false);
	let draft = $state('');
	let timer: ReturnType<typeof setTimeout> | null = null;

	function set(v: number) {
		const clamped = Math.min(max, Math.max(min, Math.round(v / step) * step));
		const rounded = Number(clamped.toFixed(4));
		if (rounded !== value) {
			value = rounded;
			onchange?.(rounded);
			haptic(5);
		}
	}

	function hold(dir: 1 | -1) {
		set(value + dir * step);
		let delay = 380;
		const tick = () => {
			set(value + dir * step);
			delay = Math.max(60, delay * 0.8);
			timer = setTimeout(tick, delay);
		};
		timer = setTimeout(tick, delay);
	}
	function release() {
		if (timer) clearTimeout(timer);
		timer = null;
	}

	function commit() {
		const n = Number(draft.replace(',', '.'));
		if (!Number.isNaN(n)) set(n);
		editing = false;
	}

	const btn =
		'grid size-14 shrink-0 place-items-center rounded-full bg-surface-2 text-text transition active:scale-95 active:bg-surface-3 disabled:opacity-30 touch-manipulation select-none';
</script>

<div class="flex items-center gap-2" role="group" aria-label={label}>
	<button
		type="button"
		class={btn}
		aria-label="{t('ui.decrease')} {label}"
		disabled={value <= min}
		onpointerdown={() => hold(-1)}
		onpointerup={release}
		onpointerleave={release}
		onpointercancel={release}
		onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), set(value - step))}
	>
		<Minus size={22} strokeWidth={2.4} />
	</button>
	<div class="flex min-w-0 flex-1 flex-col items-center">
		{#if editing}
			<!-- svelte-ignore a11y_autofocus -->
			<input
				class="num h-14 w-full rounded-2xl bg-surface-2 text-center text-[34px] leading-none font-semibold tracking-tight caret-text outline-none"
				inputmode="decimal"
				aria-label={label}
				bind:value={draft}
				onblur={commit}
				onkeydown={(e) => e.key === 'Enter' && commit()}
				autofocus
			/>
		{:else}
			<button
				type="button"
				class="num h-14 w-full rounded-2xl text-[34px] leading-none font-semibold tracking-tight active:bg-surface-2"
				aria-label="{label}: {fmt(value, digits)} {unit}"
				onclick={() => {
					draft = String(value);
					editing = true;
				}}
			>
				{fmt(value, digits)}
			</button>
		{/if}
		{#if unit}<span class="mt-1 text-xs font-medium text-muted">{unit}</span>{/if}
	</div>
	<button
		type="button"
		class={btn}
		aria-label="{t('ui.increase')} {label}"
		disabled={value >= max}
		onpointerdown={() => hold(1)}
		onpointerup={release}
		onpointerleave={release}
		onpointercancel={release}
		onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), set(value + step))}
	>
		<Plus size={22} strokeWidth={2.4} />
	</button>
</div>
