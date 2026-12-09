<script lang="ts">
	/*
	 * The AI mark: a single four-pointed sparkle with concave sides.
	 * Use it for anything the AI does (coach, generate/regenerate actions, AI-made results).
	 * tone="current" follows the text color (for buttons); tone="gradient" uses the trend→data colors.
	 */
	let {
		size = 18,
		tone = 'current',
		class: cls = '',
		title
	}: { size?: number; tone?: 'current' | 'gradient'; class?: string; title?: string } = $props();

	const uid = $props.id();
	const gid = `ai-sparkle-${uid}`;
</script>

<svg
	width={size}
	height={size}
	viewBox="0 0 24 24"
	class="shrink-0 {cls}"
	role={title ? 'img' : undefined}
	aria-hidden={title ? undefined : 'true'}
	aria-label={title}
>
	{#if tone === 'gradient'}
		<defs>
			<linearGradient id={gid} x1="3" y1="21" x2="21" y2="3" gradientUnits="userSpaceOnUse">
				<stop offset="0" stop-color="var(--lm-data)" />
				<stop offset="1" stop-color="var(--lm-trend)" />
			</linearGradient>
		</defs>
	{/if}
	<path
		d="M12 1.75c.55 5.35 4.9 9.7 10.25 10.25C16.9 12.55 12.55 16.9 12 22.25 11.45 16.9 7.1 12.55 1.75 12 7.1 11.45 11.45 7.1 12 1.75Z"
		fill={tone === 'gradient' ? `url(#${gid})` : 'currentColor'}
	/>
</svg>
