<script lang="ts">
	// Thin meter. `value` is 0..1; color is a CSS color (default: text). Track is a lighter surface step.
	let {
		value,
		color = 'var(--lm-text)',
		height = 6,
		label,
		class: cls = ''
	}: { value: number; color?: string; height?: number; label?: string; class?: string } = $props();
	const pct = $derived(Math.max(0, Math.min(1, value || 0)) * 100);
</script>

<div
	class="w-full overflow-hidden rounded-full bg-surface-3 {cls}"
	style:height="{height}px"
	role="progressbar"
	aria-label={label}
	aria-valuemin={0}
	aria-valuemax={100}
	aria-valuenow={Math.round(pct)}
>
	<div class="h-full rounded-full transition-[width] duration-500 ease-[var(--ease-out-quint)]" style:width="{pct}%" style:background={color}></div>
</div>
