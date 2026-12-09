<script lang="ts">
	// Small inline SVG flags for the language picker (emoji flags don't render on Windows).
	let { code, size = 20 }: { code: 'en' | 'id'; size?: number } = $props();
	const h = $derived(Math.round((size * 2) / 3));
</script>

<svg width={size} height={h} viewBox="0 0 30 20" class="shrink-0 overflow-hidden rounded-[3px] ring-1 ring-black/10" aria-hidden="true">
	{#if code === 'id'}
		<rect width="30" height="10" fill="#E70011" />
		<rect y="10" width="30" height="10" fill="#FFFFFF" />
	{:else}
		<!-- United States, simplified for small sizes. -->
		<rect width="30" height="20" fill="#FFFFFF" />
		{#each [0, 2, 4, 6, 8, 10, 12] as i (i)}
			<rect y={(i * 20) / 13} width="30" height={20 / 13} fill="#B22234" />
		{/each}
		<rect width="13" height={(7 * 20) / 13} fill="#3C3B6E" />
		{#each [0, 1, 2, 3] as r (r)}
			{#each [0, 1, 2, 3, 4] as c (c)}
				<circle cx={1.6 + c * 2.45 + (r % 2) * 1.2} cy={1.4 + r * 2.4} r="0.45" fill="#FFFFFF" />
			{/each}
		{/each}
	{/if}
</svg>
