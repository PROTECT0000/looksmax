<script lang="ts" generics="V extends string">
	// Pill segmented control (e.g. 1W 1M 3M). Keyboard: arrow keys move the selection.
	let {
		options,
		value = $bindable(),
		label,
		size = 'md',
		onchange,
		class: cls = ''
	}: {
		options: { value: V; label: string }[];
		value: V;
		label: string;
		size?: 'sm' | 'md';
		onchange?: (v: V) => void;
		class?: string;
	} = $props();

	const idx = $derived(Math.max(0, options.findIndex((o) => o.value === value)));
	let buttons: HTMLButtonElement[] = $state([]);

	function select(i: number) {
		const o = options[(i + options.length) % options.length];
		value = o.value;
		onchange?.(o.value);
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
			e.preventDefault();
			const next = (idx + (e.key === 'ArrowRight' ? 1 : -1) + options.length) % options.length;
			select(next);
			buttons[next]?.focus();
		}
	}
</script>

<div
	role="radiogroup"
	aria-label={label}
	tabindex="-1"
	class="relative flex rounded-full bg-surface-2 p-0.5 {size === 'sm' ? 'h-8' : 'h-10'} {cls}"
	{onkeydown}
>
	<span
		class="absolute top-0.5 bottom-0.5 left-0.5 rounded-full bg-surface-3 transition-transform duration-200 ease-[var(--ease-out-quint)]"
		style:width="calc((100% - 4px) / {options.length})"
		style:transform="translateX({idx * 100}%)"
		aria-hidden="true"
	></span>
	{#each options as o, i (o.value)}
		<button
			bind:this={buttons[i]}
			type="button"
			role="radio"
			aria-checked={o.value === value}
			tabindex={o.value === value ? 0 : -1}
			class="relative z-10 flex-1 rounded-full font-semibold transition-colors {size === 'sm' ? 'text-xs' : 'text-[13px]'} {o.value === value
				? 'text-text'
				: 'text-muted'}"
			onclick={() => select(i)}
		>
			{o.label}
		</button>
	{/each}
</div>
