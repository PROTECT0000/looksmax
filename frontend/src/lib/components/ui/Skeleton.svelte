<script lang="ts">
	let { class: cls = 'h-4 w-full', rounded = 'rounded-xl' }: { class?: string; rounded?: string } = $props();
</script>

<div
	class="animate-shimmer bg-[linear-gradient(90deg,var(--lm-surface-2)_25%,var(--lm-surface-3)_50%,var(--lm-surface-2)_75%)] bg-[length:200%_100%] {rounded} {cls}"
	aria-hidden="true"
></div>
