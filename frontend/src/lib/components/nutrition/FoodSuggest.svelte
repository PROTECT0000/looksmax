<script lang="ts">
	// Text input with catalog suggestions (GET /foods/search). Picking a suggestion calls onpick;
	// committing free text (Enter / blur) calls oncommit. `ondone` fires once the input loses focus.
	import { api } from '#lib/api/client.js';
	import { fmt, t } from '#lib/i18n/i18n.svelte.js';
	import { debounce } from '#lib/util/haptics.js';
	import type { Food } from '#lib/api/types.js';

	let {
		value = $bindable(''),
		label,
		onpick,
		oncommit,
		ondone,
		autofocus = false
	}: {
		value?: string;
		label: string;
		onpick: (f: Food) => void;
		oncommit?: (name: string) => void;
		ondone?: () => void;
		/** Focus (and select) the input when it mounts, e.g. after tapping a "rename" button. */
		autofocus?: boolean;
	} = $props();

	let results = $state<Food[]>([]);
	let focused = $state(false);
	let dirty = $state(false);
	const uid = $props.id();
	let input: HTMLInputElement | undefined = $state();

	$effect(() => {
		if (!autofocus || !input) return;
		input.focus({ preventScroll: true });
		input.select();
	});

	const search = debounce(async (q: string) => {
		if (q.trim().length < 2) {
			results = [];
			return;
		}
		try {
			results = (await api.get<Food[]>('/foods/search', { query: { q } })).slice(0, 5);
		} catch {
			results = [];
		}
	}, 250);

	function pick(f: Food) {
		value = f.name;
		results = [];
		dirty = false;
		onpick(f);
	}

	function commit() {
		if (dirty && value.trim()) oncommit?.(value.trim());
		dirty = false;
	}
</script>

<div class="relative">
	<input
		bind:this={input}
		class="field h-11 text-[15px] font-semibold"
		aria-label={label}
		role="combobox"
		aria-expanded={focused && results.length > 0}
		aria-controls="{uid}-list"
		aria-autocomplete="list"
		bind:value
		oninput={() => {
			dirty = true;
			search(value);
		}}
		onfocus={() => (focused = true)}
		onblur={() => setTimeout(() => {
			focused = false;
			commit();
			ondone?.();
		}, 150)}
		onkeydown={(e) => {
			if (e.key === 'Enter') {
				e.preventDefault();
				results = [];
				commit();
				input?.blur();
			}
		}}
	/>
	{#if focused && results.length}
		<ul id="{uid}-list" role="listbox" class="absolute inset-x-0 top-full z-30 mt-1 overflow-hidden rounded-2xl bg-surface-2 shadow-xl ring-1 ring-border">
			{#each results as f (f.id)}
				<li role="option" aria-selected="false">
					<button
						type="button"
						class="flex min-h-11 w-full items-center justify-between gap-2 px-3 py-2 text-left text-sm active:bg-surface-3"
						onpointerdown={(e) => e.preventDefault()}
						onclick={() => pick(f)}
					>
						<span class="min-w-0">
							<span class="block truncate font-medium">{f.name}</span>
							{#if f.local_name}<span class="block truncate text-xs text-muted">{f.local_name}</span>{/if}
						</span>
						<span class="num shrink-0 text-xs text-muted">{fmt(f.kcal_per_100g)} {t('unit.kcal')}/100g</span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>
