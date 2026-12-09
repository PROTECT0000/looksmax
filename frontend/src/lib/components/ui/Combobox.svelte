<script lang="ts">
	/*
	 * Select-like combobox over a fixed option list: type to filter, or open it as a dropdown with the chevron.
	 * The bound value is always one of the option values (free text is not kept).
	 */
	import { ChevronDown } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	type Option = { value: string; label: string };
	let {
		options,
		value = $bindable(''),
		id,
		placeholder,
		required = false
	}: { options: Option[]; value?: string; id: string; placeholder?: string; required?: boolean } = $props();

	let text = $state('');
	let open = $state(false);
	let activeIdx = $state(-1);
	let typing = $state(false);

	// Show the selected option's label whenever the user is not typing.
	$effect(() => {
		if (!typing) text = options.find((o) => o.value === value)?.label ?? '';
	});

	const filtered = $derived.by(() => {
		const q = text.trim().toLowerCase();
		if (!typing || !q) return options;
		return options.filter((o) => o.label.toLowerCase().includes(q) || o.value.toLowerCase().includes(q));
	});

	function choose(o: Option) {
		value = o.value;
		typing = false;
		text = o.label;
		open = false;
	}

	function close() {
		// Accept an exact (case-insensitive) label match; otherwise restore the current selection.
		const exact = options.find((o) => o.label.toLowerCase() === text.trim().toLowerCase());
		if (exact) value = exact.value;
		typing = false;
		open = false;
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			open = true;
			const n = filtered.length;
			if (n) activeIdx = e.key === 'ArrowDown' ? (activeIdx + 1) % n : (activeIdx - 1 + n) % n;
		} else if (e.key === 'Enter' && open && filtered[activeIdx]) {
			e.preventDefault();
			choose(filtered[activeIdx]);
		} else if (e.key === 'Escape') {
			close();
		}
	}
</script>

<div class="relative">
	<input
		{id}
		class="field pr-11"
		bind:value={text}
		oninput={() => {
			typing = true;
			open = true;
			activeIdx = 0;
		}}
		onfocus={() => (open = true)}
		onblur={() => setTimeout(close, 120)}
		{onkeydown}
		{placeholder}
		{required}
		role="combobox"
		aria-expanded={open && filtered.length > 0}
		aria-controls="{id}-list"
		aria-autocomplete="list"
		aria-activedescendant={activeIdx >= 0 && open ? `${id}-opt-${activeIdx}` : undefined}
		autocomplete="off"
	/>
	<button
		type="button"
		tabindex="-1"
		class="absolute inset-y-0 right-0 grid w-11 place-items-center text-muted"
		aria-label={t('me.skin.show_options')}
		onpointerdown={(e) => e.preventDefault()}
		onclick={() => (open = !open)}
	>
		<ChevronDown size={18} class="transition-transform {open ? 'rotate-180' : ''}" />
	</button>
	{#if open && filtered.length > 0}
		<ul id="{id}-list" role="listbox" class="absolute inset-x-0 top-[calc(100%+6px)] z-30 max-h-64 overflow-y-auto rounded-2xl bg-surface-3 py-1.5 shadow-[0_12px_32px_rgba(0,0,0,0.45)] ring-1 ring-border">
			{#each filtered as o, i (o.value)}
				<!-- Keyboard selection is handled by the input (ARIA combobox pattern). -->
				<!-- svelte-ignore a11y_click_events_have_key_events -->
				<li
					id="{id}-opt-{i}"
					role="option"
					aria-selected={o.value === value}
					class="flex min-h-11 cursor-pointer items-center justify-between px-4 text-[15px] {i === activeIdx ? 'bg-surface-2' : ''} {o.value === value ? 'font-semibold' : ''}"
					onpointerdown={(e) => e.preventDefault()}
					onclick={() => choose(o)}
				>
					{o.label}
				</li>
			{/each}
		</ul>
	{/if}
</div>
