<script lang="ts">
	// Brand wordmark: uppercase text only, matching the landing navbar.
	let { size = 22, class: cls = '' }: { size?: number; class?: string } = $props();
</script>

<span class="font-black tracking-[-0.02em] uppercase {cls}" style="font-size: {size}px">Looksmax</span>
