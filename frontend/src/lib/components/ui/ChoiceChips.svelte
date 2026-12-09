<script lang="ts" generics="V extends string | number">
	// Wrapping pill chips. Single-select (value: V) or multi-select (values: V[]).
	import { Check } from '@lucide/svelte';

	let {
		options,
		value = $bindable(),
		values = $bindable(),
		multiple = false,
		label,
		size = 'md',
		onchange,
		class: cls = ''
	}: {
		options: { value: V; label: string }[];
		value?: V | null;
		values?: V[];
		multiple?: boolean;
		label: string;
		size?: 'sm' | 'md';
		onchange?: () => void;
		class?: string;
	} = $props();

	function isOn(v: V) {
		return multiple ? (values ?? []).includes(v) : value === v;
	}
	function toggle(v: V) {
		if (multiple) {
			const cur = values ?? [];
			values = cur.includes(v) ? cur.filter((x) => x !== v) : [...cur, v];
		} else {
			value = v;
		}
		onchange?.();
	}
</script>

<div class="flex flex-wrap gap-2 {cls}" role={multiple ? 'group' : 'radiogroup'} aria-label={label}>
	{#each options as o (o.value)}
		{@const on = isOn(o.value)}
		<button
			type="button"
			role={multiple ? 'checkbox' : 'radio'}
			aria-checked={on}
			class="inline-flex items-center gap-1.5 rounded-full font-medium transition-colors duration-150 {size === 'sm'
				? 'min-h-9 px-3 text-[13px]'
				: 'min-h-11 px-4 text-[15px]'} {on ? 'bg-inverse text-inverse-text' : 'bg-surface-2 text-text active:bg-surface-3'}"
			onclick={() => toggle(o.value)}
		>
			{#if multiple && on}<Check size={15} strokeWidth={2.6} aria-hidden="true" />{/if}
			{o.label}
		</button>
	{/each}
</div>
