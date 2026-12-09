<script lang="ts">
	/*
	 * The AI mark: a single four-pointed sparkle with concave sides.
	 * Use it for anything the AI does (coach, generate/regenerate actions, AI-made results).
	 * It always follows the current text color (neutral); `tone` is kept for compatibility and ignored.
	 */
	let {
		size = 18,
		tone: _tone = 'current',
		class: cls = '',
		title
	}: { size?: number; tone?: 'current' | 'gradient'; class?: string; title?: string } = $props();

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
	<path
		d="M12 1.75c.55 5.35 4.9 9.7 10.25 10.25C16.9 12.55 12.55 16.9 12 22.25 11.45 16.9 7.1 12.55 1.75 12 7.1 11.45 11.45 7.1 12 1.75Z"
		fill="currentColor"
	/>
</svg>
