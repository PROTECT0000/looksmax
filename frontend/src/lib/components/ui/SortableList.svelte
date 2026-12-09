<script lang="ts" generics="T">
	/*
	 * Reorderable list: press and hold a row (~300 ms) to lift it, drag vertically, release to drop.
	 * - Touch: a quick swipe still scrolls; only a hold lifts the row (then page scrolling is blocked).
	 * - Mouse: holding works too; pressing the grip starts dragging immediately.
	 * - Keyboard: focus the grip, Space/Enter to pick up, Arrow Up/Down to move, Space/Enter/Esc to drop.
	 * - Auto-scrolls the nearest scroll container while dragging near its edges.
	 */
	import type { Snippet } from 'svelte';
	import { tick } from 'svelte';
	import { GripVertical } from '@lucide/svelte';
	import { haptic, prefersReducedMotion } from '#lib/util/haptics.js';
	import { t } from '#lib/i18n/i18n.svelte.js';

	type RowState = { index: number; dragging: boolean };

	let {
		items,
		key,
		label,
		onreorder,
		row,
		holdMs = 300,
		gap = 0,
		class: cls = '',
		itemClass = ''
	}: {
		items: T[];
		key: (item: T) => string;
		/** Accessible name of an item, used for the grip label and announcements. */
		label: (item: T) => string;
		onreorder: (next: T[]) => void;
		row: Snippet<[T, RowState]>;
		holdMs?: number;
		/** Vertical gap between rows in px (must match the list's CSS gap). */
		gap?: number;
		class?: string;
		itemClass?: string;
	} = $props();

	let listEl: HTMLUListElement | undefined = $state();
	let dragIndex = $state(-1);
	let overIndex = $state(-1);
	let offsetY = $state(0);
	let kbIndex = $state(-1); // keyboard "grabbed" row
	let announcement = $state('');

	// Drag bookkeeping (not reactive).
	let pending: { timer: ReturnType<typeof setTimeout>; x: number; y: number; pointerId: number; index: number; el: HTMLElement } | null = null;
	let startY = 0;
	let lastClientY = 0;
	let tops: number[] = [];
	let heights: number[] = [];
	let scroller: HTMLElement | null = null;
	let startScroll = 0;
	let raf = 0;

	const lifted = $derived(dragIndex >= 0);

	function scrollParent(el: HTMLElement | null): HTMLElement | null {
		for (let p = el?.parentElement; p; p = p.parentElement) {
			const oy = getComputedStyle(p).overflowY;
			if ((oy === 'auto' || oy === 'scroll') && p.scrollHeight > p.clientHeight) return p;
		}
		return (document.scrollingElement as HTMLElement) ?? null;
	}

	function rows(): HTMLElement[] {
		return listEl ? Array.from(listEl.querySelectorAll<HTMLElement>(':scope > li[data-sortable]')) : [];
	}

	function onPointerDown(e: PointerEvent, index: number, fromGrip = false) {
		if (e.button !== 0 || lifted) return;
		const target = e.target as Element;
		// Interactive children (toggles, buttons, inputs) keep working; the grip is the exception.
		if (!fromGrip && target.closest('button, a, input, select, textarea, label, [data-no-drag]')) return;
		const el = e.currentTarget as HTMLElement;
		const li = (fromGrip ? el.closest('li') : el) as HTMLElement;
		cancelPending();
		pending = {
			timer: setTimeout(() => lift(), fromGrip && e.pointerType === 'mouse' ? 0 : holdMs),
			x: e.clientX,
			y: e.clientY,
			pointerId: e.pointerId,
			index,
			el: li
		};
		lastClientY = e.clientY;
		window.addEventListener('pointermove', onPointerMove, { passive: false });
		window.addEventListener('pointerup', onPointerUp);
		window.addEventListener('pointercancel', onPointerCancel);
	}

	function lift() {
		if (!pending) return;
		const { index, el, pointerId, y } = pending;
		clearTimeout(pending.timer);
		pending = null;
		const els = rows();
		tops = els.map((r) => r.offsetTop);
		heights = els.map((r) => r.offsetHeight);
		scroller = scrollParent(listEl ?? null);
		startScroll = scroller?.scrollTop ?? 0;
		startY = y;
		offsetY = lastClientY - y;
		dragIndex = index;
		overIndex = index;
		try {
			el.setPointerCapture(pointerId);
		} catch {
			/* pointer already released */
		}
		haptic(15);
		raf = requestAnimationFrame(autoScroll);
	}

	function onPointerMove(e: PointerEvent) {
		lastClientY = e.clientY;
		if (pending && !lifted) {
			// Moving before the hold completes means the user is scrolling or swiping: abort.
			if (Math.hypot(e.clientX - pending.x, e.clientY - pending.y) > 8) {
				cancelPending();
				detach();
			}
			return;
		}
		if (!lifted) return;
		e.preventDefault();
		update();
	}

	function update() {
		const scrollDelta = (scroller?.scrollTop ?? 0) - startScroll;
		offsetY = lastClientY - startY + scrollDelta;
		const d = dragIndex;
		const center = tops[d] + heights[d] / 2 + offsetY;
		let next = d;
		for (let j = d + 1; j < tops.length; j++) if (center > tops[j] + heights[j] / 2) next = j;
		for (let j = d - 1; j >= 0; j--) if (center < tops[j] + heights[j] / 2) next = j;
		if (next !== overIndex) {
			overIndex = next;
			haptic(5);
		}
	}

	function autoScroll() {
		if (!lifted) return;
		if (scroller) {
			const rect =
				scroller === document.scrollingElement
					? { top: 0, bottom: window.innerHeight }
					: scroller.getBoundingClientRect();
			const edge = 56;
			let dy = 0;
			if (lastClientY < rect.top + edge) dy = -Math.ceil((rect.top + edge - lastClientY) / 6);
			else if (lastClientY > rect.bottom - edge) dy = Math.ceil((lastClientY - (rect.bottom - edge)) / 6);
			if (dy) {
				scroller.scrollTop += dy;
				update();
			}
		}
		raf = requestAnimationFrame(autoScroll);
	}

	function onPointerUp() {
		if (lifted) drop();
		cancelPending();
		detach();
	}

	function onPointerCancel() {
		cancelPending();
		detach();
		reset();
	}

	function drop() {
		const from = dragIndex;
		const to = overIndex;
		reset();
		if (from !== to && from >= 0 && to >= 0) {
			commit(from, to);
			haptic(10);
		}
	}

	function commit(from: number, to: number) {
		const next = [...items];
		const [moved] = next.splice(from, 1);
		next.splice(to, 0, moved);
		onreorder(next);
		announcement = t('common.reorder.moved', { name: label(moved), pos: to + 1, total: next.length });
	}

	function reset() {
		cancelAnimationFrame(raf);
		dragIndex = -1;
		overIndex = -1;
		offsetY = 0;
	}

	function cancelPending() {
		if (pending) clearTimeout(pending.timer);
		pending = null;
	}

	function detach() {
		window.removeEventListener('pointermove', onPointerMove);
		window.removeEventListener('pointerup', onPointerUp);
		window.removeEventListener('pointercancel', onPointerCancel);
	}

	// Block native scrolling while a row is lifted (must be a non-passive touchmove listener).
	$effect(() => {
		const el = listEl;
		if (!el) return;
		const block = (e: TouchEvent) => {
			if (dragIndex >= 0) e.preventDefault();
		};
		el.addEventListener('touchmove', block, { passive: false });
		return () => el.removeEventListener('touchmove', block);
	});

	$effect(() => () => {
		cancelPending();
		detach();
		cancelAnimationFrame(raf);
	});

	/** Translate for each row while dragging: the lifted row follows the finger, the others make room. */
	function shiftFor(i: number): number {
		if (!lifted) return 0;
		if (i === dragIndex) return offsetY;
		const room = heights[dragIndex] + gap;
		if (dragIndex < overIndex && i > dragIndex && i <= overIndex) return -room;
		if (dragIndex > overIndex && i >= overIndex && i < dragIndex) return room;
		return 0;
	}

	async function onGripKey(e: KeyboardEvent, index: number) {
		const grabbed = kbIndex === index;
		if (e.key === ' ' || e.key === 'Enter') {
			e.preventDefault();
			kbIndex = grabbed ? -1 : index;
			announcement = grabbed
				? t('common.reorder.dropped', { name: label(items[index]), pos: index + 1, total: items.length })
				: t('common.reorder.grabbed', { name: label(items[index]) });
		} else if (grabbed && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
			e.preventDefault();
			const to = index + (e.key === 'ArrowUp' ? -1 : 1);
			if (to < 0 || to >= items.length) return;
			commit(index, to);
			kbIndex = to;
			await tick();
			rows()[to]?.querySelector<HTMLElement>('[data-grip]')?.focus();
		} else if (grabbed && (e.key === 'Escape' || e.key === 'Tab')) {
			kbIndex = -1;
		}
	}

	const smooth = $derived(!prefersReducedMotion());
	const uid = $props.id();
</script>

<ul bind:this={listEl} class="relative flex flex-col {cls}" style:gap="{gap}px" aria-roledescription={t('common.reorder.list')}>
	{#each items as item, i (key(item))}
		{@const dragging = i === dragIndex}
		<li
			data-sortable
			class="relative flex items-center select-none [-webkit-touch-callout:none] {itemClass} {dragging
				? 'z-10 rounded-2xl bg-surface-2 shadow-[0_12px_32px_-8px_rgb(0_0_0/0.55)]'
				: ''} {kbIndex === i ? 'rounded-2xl ring-2 ring-text/40' : ''}"
			style:transform={lifted ? `translateY(${shiftFor(i)}px)${dragging ? ' scale(1.02)' : ''}` : undefined}
			style:transition={dragging || !smooth ? 'none' : 'transform 180ms cubic-bezier(0.2, 0, 0, 1)'}
			style:cursor={dragging ? 'grabbing' : undefined}
			onpointerdown={(e) => onPointerDown(e, i)}
			oncontextmenu={(e) => (pending || lifted) && e.preventDefault()}
		>
			<button
				type="button"
				data-grip
				class="grid size-11 shrink-0 cursor-grab touch-none place-items-center rounded-full text-subtle transition-colors hover:text-muted focus-visible:text-text active:cursor-grabbing"
				aria-label={t('common.reorder.handle', { name: label(item) })}
				aria-pressed={kbIndex === i}
				aria-describedby="{uid}-hint"
				onpointerdown={(e) => {
					e.stopPropagation();
					onPointerDown(e, i, true);
				}}
				onkeydown={(e) => onGripKey(e, i)}
				onblur={() => kbIndex === i && (kbIndex = -1)}
			>
				<GripVertical size={18} />
			</button>
			<div class="min-w-0 flex-1">
				{@render row(item, { index: i, dragging })}
			</div>
		</li>
	{/each}
</ul>
<p id="{uid}-hint" class="sr-only">{t('common.reorder.hint')}</p>
<p class="sr-only" aria-live="assertive">{announcement}</p>
