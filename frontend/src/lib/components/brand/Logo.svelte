<script lang="ts">
	// Brand mark: a face outline crossed by dashed facial-thirds guides. Optional wordmark.
	let { size = 28, wordmark = true, class: cls = '' }: { size?: number; wordmark?: boolean; class?: string } = $props();
</script>

<span class="inline-flex items-center gap-2 {cls}">
	<svg width={size} height={size} viewBox="0 0 64 64" aria-hidden={wordmark ? 'true' : undefined} role={wordmark ? undefined : 'img'} aria-label={wordmark ? undefined : 'Looksmax'}>
		<rect width="64" height="64" rx="15" fill="var(--lm-inverse)" />
		<g fill="none" stroke="var(--lm-inverse-text)" stroke-linecap="round">
			<path d="M32 13c-8 0-13 7-13 17 0 11 6 21 13 21s13-10 13-21c0-10-5-17-13-17z" stroke-width="4" />
			<path d="M12 26h40M12 39h40" stroke-width="2.5" stroke-dasharray="3 4" />
		</g>
	</svg>
	{#if wordmark}<span class="text-[17px] font-semibold tracking-[-0.02em]">Looksmax</span>{/if}
</span>
