<script lang="ts">
	let { text, href, action }: { text: string; href?: string; action?: string } = $props();
</script>

<div class="flex items-center justify-between gap-3 rounded-2xl bg-surface-2 px-4 py-3">
	<p class="text-[13px] leading-snug text-muted">{text}</p>
	{#if href && action}
		<a {href} class="inline-flex min-h-10 shrink-0 items-center rounded-full bg-surface-3 px-3.5 text-[13px] font-semibold">{action}</a>
	{/if}
</div>
