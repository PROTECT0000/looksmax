<script lang="ts">
	// Framing guide for face photos: oval + eye line. Drawn in a 3:4 box (matches PhotoCapture).
	let { variant = 'front', class: cls = '' }: { variant?: 'front' | 'side' | 'angle45'; class?: string } = $props();
	const uid = $props.id();
	const cx = $derived(variant === 'side' ? 52 : variant === 'angle45' ? 51 : 50);
	const rx = $derived(variant === 'side' ? 25 : 29);
</script>

<svg viewBox="0 0 100 133" class="pointer-events-none absolute inset-0 h-full w-full {cls}" aria-hidden="true" preserveAspectRatio="none">
	<defs>
		<mask id="fg-{uid}">
			<rect width="100" height="133" fill="white" />
			<ellipse {cx} cy="60" {rx} ry="40" fill="black" />
		</mask>
	</defs>
	<rect width="100" height="133" fill="black" opacity="0.38" mask="url(#fg-{uid})" />
	<ellipse {cx} cy="60" {rx} ry="40" fill="none" stroke="white" stroke-width="0.6" stroke-dasharray="2 1.6" opacity="0.9" />
	<line x1={cx - rx + 4} x2={cx + rx - 4} y1="54" y2="54" stroke="white" stroke-width="0.4" stroke-dasharray="1 1.2" opacity="0.75" />
</svg>
