<script lang="ts">
	/*
	 * One iOS-style wheel column: vertical scroll-snap list where the centered row is the value.
	 * Rows tilt and fade with distance from the center. Disabled rows (out of min/max) are dimmed and
	 * the wheel springs back to the nearest enabled row. Keyboard: Arrow keys, Page Up/Down, Home/End.
	 */
	import { haptic, prefersReducedMotion } from '#lib/util/haptics.js';

	type Option = { value: number; label: string; disabled?: boolean };

	let {
		options,
		value = $bindable(),
		label,
		width = 'flex-1',
		align = 'center'
	}: { options: Option[]; value: number; label: string; width?: string; align?: 'start' | 'center' | 'end' } = $props();

	const ROW = 36; // px per row
	const VISIBLE = 5; // rows visible (odd)
	const PAD = ((VISIBLE - 1) / 2) * ROW;

	let el: HTMLDivElement | undefined = $state();
	let scrollTop = $state(0);
	let settleTimer: ReturnType<typeof setTimeout> | undefined;
	let programmatic = false;
	let lastTickIndex = -1;
	let mounted = false;

	const index = $derived(Math.max(0, options.findIndex((o) => o.value === value)));
	const centerFloat = $derived(scrollTop / ROW);

	function scrollToIndex(i: number, smooth: boolean) {
		if (!el) return;
		programmatic = true;
		el.scrollTo({ top: i * ROW, behavior: smooth && !prefersReducedMotion() ? 'smooth' : 'instant' });
		clearTimeout(settleTimer);
		settleTimer = setTimeout(() => (programmatic = false), smooth ? 350 : 50);
	}

	// Keep the wheel positioned on the bound value (initial mount and external changes).
	$effect(() => {
		const i = index;
		if (!el) return;
		// First paint jumps instantly; later external changes (or clamping) animate.
		if (Math.round(el.scrollTop / ROW) !== i) scrollToIndex(i, mounted);
		mounted = true;
	});

	function nearestEnabled(i: number): number {
		if (!options[i]?.disabled) return i;
		for (let d = 1; d < options.length; d++) {
			if (options[i - d] && !options[i - d].disabled) return i - d;
			if (options[i + d] && !options[i + d].disabled) return i + d;
		}
		return i;
	}

	function settle() {
		if (!el) return;
		const raw = Math.min(options.length - 1, Math.max(0, Math.round(el.scrollTop / ROW)));
		const i = nearestEnabled(raw);
		if (i !== raw || Math.abs(el.scrollTop - i * ROW) > 1) scrollToIndex(i, true);
		if (options[i] && options[i].value !== value) value = options[i].value;
	}

	function onScroll() {
		if (!el) return;
		scrollTop = el.scrollTop;
		const i = Math.round(el.scrollTop / ROW);
		if (i !== lastTickIndex) {
			if (lastTickIndex !== -1 && !programmatic) haptic(4);
			lastTickIndex = i;
		}
		if (programmatic) return;
		clearTimeout(settleTimer);
		settleTimer = setTimeout(settle, 120); // fallback when `scrollend` is unsupported
	}

	function step(delta: number) {
		let i = index + delta;
		i = Math.min(options.length - 1, Math.max(0, i));
		// Skip disabled rows in the direction of travel.
		while (options[i]?.disabled && i > 0 && i < options.length - 1) i += Math.sign(delta) || 1;
		if (options[i] && !options[i].disabled) {
			value = options[i].value;
			haptic(4);
		}
	}

	function onKey(e: KeyboardEvent) {
		const map: Record<string, number> = { ArrowUp: -1, ArrowDown: 1, PageUp: -5, PageDown: 5, Home: -options.length, End: options.length };
		if (e.key in map) {
			e.preventDefault();
			step(map[e.key]);
		}
	}

	function rowStyle(i: number): string {
		const d = i - centerFloat;
		const ad = Math.min(Math.abs(d), 3);
		const rotate = Math.max(-75, Math.min(75, d * 22));
		return `transform: rotateX(${-rotate}deg) translateZ(0); opacity: ${Math.max(0.15, 1 - ad * 0.3)};`;
	}
</script>

<div
	class="relative {width} outline-none focus-visible:rounded-xl focus-visible:ring-2 focus-visible:ring-text/30"
	role="spinbutton"
	tabindex="0"
	aria-label={label}
	aria-valuenow={value}
	aria-valuetext={options[index]?.label}
	aria-valuemin={options[0]?.value}
	aria-valuemax={options[options.length - 1]?.value}
	onkeydown={onKey}
>
	<div
		bind:this={el}
		class="no-scrollbar relative snap-y snap-mandatory overflow-y-scroll overscroll-contain [perspective:600px]"
		style:height="{ROW * VISIBLE}px"
		style:padding-block="{PAD}px"
		style:mask-image="linear-gradient(to bottom, transparent, #000 30%, #000 70%, transparent)"
		style:-webkit-mask-image="linear-gradient(to bottom, transparent, #000 30%, #000 70%, transparent)"
		onscroll={onScroll}
		onscrollend={() => {
			if (!programmatic) settle();
		}}
		aria-hidden="true"
	>
		{#each options as o, i (o.value)}
			<button
				type="button"
				tabindex="-1"
				class="num flex w-full snap-center items-center px-3 text-[20px] tracking-tight transition-colors {align === 'start'
					? 'justify-start'
					: align === 'end'
						? 'justify-end'
						: 'justify-center'} {o.disabled ? 'text-subtle' : i === index ? 'font-medium text-text' : 'text-muted'}"
				style:height="{ROW}px"
				style={rowStyle(i)}
				onclick={() => {
					if (!o.disabled) value = o.value;
				}}
			>
				{o.label}
			</button>
		{/each}
	</div>
</div>
