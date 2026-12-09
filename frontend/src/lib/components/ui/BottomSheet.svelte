<script lang="ts">
	// Bottom sheet dialog: drag handle + swipe-to-dismiss, focus trap, Esc to close, scroll lock.
	import type { Snippet } from 'svelte';
	import { fade, fly } from 'svelte/transition';
	import { cubicOut } from 'svelte/easing';
	import { X } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let {
		open = $bindable(false),
		title,
		description,
		children,
		footer,
		onclose,
		fullHeight = false,
		dismissible = true
	}: {
		open?: boolean;
		title?: string;
		description?: string;
		children: Snippet;
		footer?: Snippet;
		onclose?: () => void;
		/** Expands to ~92dvh (e.g. search lists). */
		fullHeight?: boolean;
		dismissible?: boolean;
	} = $props();

	let panel: HTMLDivElement | undefined = $state();
	let dragY = $state(0);
	let dragging = $state(false);
	let startY = 0;
	let startT = 0;
	let returnFocus: HTMLElement | null = null;
	const uid = $props.id();

	function close() {
		if (!dismissible) return;
		open = false;
		onclose?.();
	}

	$effect(() => {
		if (!open) return;
		returnFocus = document.activeElement as HTMLElement | null;
		const prev = document.body.style.overflow;
		document.body.style.overflow = 'hidden';
		queueMicrotask(() => {
			const first = panel?.querySelector<HTMLElement>('[autofocus], input, textarea, select, button:not([data-handle])');
			(first ?? panel)?.focus({ preventScroll: true });
		});
		return () => {
			document.body.style.overflow = prev;
			returnFocus?.focus?.({ preventScroll: true });
		};
	});

	function focusables(): HTMLElement[] {
		if (!panel) return [];
		return [
			...panel.querySelectorAll<HTMLElement>(
				'a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'
			)
		].filter((el) => el.offsetParent !== null);
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.stopPropagation();
			close();
		} else if (e.key === 'Tab') {
			const els = focusables();
			if (!els.length) return;
			const first = els[0];
			const last = els[els.length - 1];
			if (e.shiftKey && document.activeElement === first) {
				e.preventDefault();
				last.focus();
			} else if (!e.shiftKey && document.activeElement === last) {
				e.preventDefault();
				first.focus();
			}
		}
	}

	function down(e: PointerEvent) {
		if (!dismissible) return;
		dragging = true;
		startY = e.clientY;
		startT = performance.now();
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
	}
	function move(e: PointerEvent) {
		if (!dragging) return;
		dragY = Math.max(0, e.clientY - startY);
	}
	function up() {
		if (!dragging) return;
		dragging = false;
		const velocity = dragY / Math.max(1, performance.now() - startT);
		if (dragY > 110 || velocity > 0.6) close();
		dragY = 0;
	}
</script>

{#if open}
	<div class="fixed inset-0 z-50 flex justify-center" role="presentation">
		<button
			type="button"
			class="absolute inset-0 cursor-default bg-black/55 backdrop-blur-[2px]"
			aria-label={t('common.close')}
			tabindex="-1"
			onclick={close}
			transition:fade={{ duration: 180 }}
		></button>
		<div
			bind:this={panel}
			role="dialog"
			aria-modal="true"
			aria-labelledby={title ? `${uid}-title` : undefined}
			aria-label={title ? undefined : t('ui.sheet')}
			tabindex="-1"
			class="absolute bottom-0 flex w-full max-w-[430px] flex-col rounded-t-[var(--radius-sheet)] bg-surface text-text shadow-[0_-8px_40px_rgba(0,0,0,0.35)] outline-none {fullHeight
				? 'h-[92dvh]'
				: 'max-h-[92dvh]'}"
			style:transform="translateY({dragY}px)"
			style:transition={dragging ? 'none' : 'transform 220ms var(--ease-out-quint)'}
			{onkeydown}
			transition:fly={{ y: 480, duration: 260, easing: cubicOut, opacity: 1 }}
		>
			<div
				class="shrink-0 touch-none cursor-grab px-5 pt-2.5 pb-1 active:cursor-grabbing"
				data-handle
				role="presentation"
				onpointerdown={down}
				onpointermove={move}
				onpointerup={up}
				onpointercancel={up}
			>
				<div class="mx-auto h-1.5 w-10 rounded-full bg-surface-3" aria-hidden="true"></div>
				{#if title}
					<div class="mt-3 flex items-start justify-between gap-3">
						<div class="min-w-0">
							<h2 id="{uid}-title" class="text-xl font-semibold tracking-tight">{title}</h2>
							{#if description}<p class="mt-1 text-sm text-muted">{description}</p>{/if}
						</div>
						{#if dismissible}
							<button
								type="button"
								data-handle
								class="-mt-1 -mr-2 grid size-11 shrink-0 place-items-center rounded-full text-muted active:bg-surface-2"
								aria-label={t('common.close')}
								onclick={close}
								onpointerdown={(e) => e.stopPropagation()}
							>
								<X size={20} />
							</button>
						{/if}
					</div>
				{/if}
			</div>
			<div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 pt-1 pb-4"><!-- pt-1 keeps focus rings of the first field from being clipped by the scroll box -->
				{@render children()}
			</div>
			{#if footer}
				<div class="shrink-0 border-t border-border px-5 pt-3 pb-[max(env(safe-area-inset-bottom),16px)]">
					{@render footer()}
				</div>
			{:else}
				<div class="h-[max(env(safe-area-inset-bottom),12px)] shrink-0"></div>
			{/if}
		</div>
	</div>
{/if}
