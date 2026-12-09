<script lang="ts">
	let {
		checked = $bindable(false),
		label,
		disabled = false,
		onchange
	}: { checked?: boolean; label: string; disabled?: boolean; onchange?: (v: boolean) => void } = $props();
</script>

<button
	type="button"
	role="switch"
	aria-checked={checked}
	aria-label={label}
	{disabled}
	class="relative inline-flex h-[31px] w-[51px] shrink-0 items-center rounded-full transition-colors duration-200 disabled:opacity-40 {checked
		? 'bg-positive'
		: 'bg-surface-3'}"
	onclick={() => {
		checked = !checked;
		onchange?.(checked);
	}}
>
	<span
		class="absolute left-[2px] size-[27px] rounded-full bg-white shadow-sm transition-transform duration-200 ease-[var(--ease-out-quint)] {checked
			? 'translate-x-5'
			: ''}"
	></span>
</button>
