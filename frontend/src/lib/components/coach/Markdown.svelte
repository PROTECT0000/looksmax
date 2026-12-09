<script lang="ts">
	// Renders the safe markdown subset (see markdown.ts) using text nodes only.
	import { parseMarkdown, type Inline } from './markdown.js';

	let { text, class: cls = '' }: { text: string; class?: string } = $props();
	const blocks = $derived(parseMarkdown(text));
</script>

{#snippet inline(nodes: Inline[])}
	{#each nodes as n, i (i)}
		{#if n.t === 'text'}{n.v}{:else if n.t === 'b'}<strong class="font-semibold">{@render inline(n.c)}</strong>{:else if n.t === 'i'}<em
				>{@render inline(n.c)}</em
			>{:else if n.t === 'code'}<code class="rounded-md bg-surface-3 px-1 py-0.5 text-[0.9em]">{n.v}</code>{:else if n.t === 'a'}<a
				href={n.href}
				class="font-medium underline decoration-subtle underline-offset-2"
				target={n.external ? '_blank' : undefined}
				rel={n.external ? 'noopener noreferrer nofollow' : undefined}>{@render inline(n.c)}</a
			>{/if}
	{/each}
{/snippet}

<div class="flex flex-col gap-2.5 text-[15px] leading-relaxed break-words {cls}">
	{#each blocks as b, i (i)}
		{#if b.t === 'p'}
			<p>
				{#each b.c as line, j (j)}{#if j > 0}<br />{/if}{@render inline(line)}{/each}
			</p>
		{:else if b.t === 'h'}
			<p class="pt-1 text-[15px] font-semibold">{@render inline(b.c)}</p>
		{:else if b.t === 'ul'}
			<ul class="flex list-disc flex-col gap-1 pl-5 marker:text-subtle">
				{#each b.items as item, j (j)}<li>{@render inline(item)}</li>{/each}
			</ul>
		{:else if b.t === 'ol'}
			<ol class="flex list-decimal flex-col gap-1 pl-5 marker:text-muted" start={b.start}>
				{#each b.items as item, j (j)}<li>{@render inline(item)}</li>{/each}
			</ol>
		{:else if b.t === 'pre'}
			<pre class="overflow-x-auto rounded-xl bg-surface-3 p-3 text-[13px]"><code>{b.v}</code></pre>
		{/if}
	{/each}
</div>
