<script lang="ts">
	// Web sources the coach cited in an answer. Only http(s) links are rendered; they open in a new tab.
	import { Globe } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { items, cited = true }: { items: { title: string; url: string }[]; cited?: boolean } = $props();

	const safe = $derived(
		items.flatMap((s) => {
			try {
				const u = new URL(s.url);
				if (u.protocol !== 'https:' && u.protocol !== 'http:') return [];
				return [{ title: s.title?.trim() || u.hostname, url: u.href, host: u.hostname.replace(/^www\./, '') }];
			} catch {
				return [];
			}
		})
	);
</script>

{#if safe.length}
	{@const heading = t(cited ? 'coach.sources' : 'coach.search_results')}
	<section class="w-full max-w-full pr-4" aria-label={heading}>
		<p class="mb-1.5 text-[12px] font-medium tracking-wide text-subtle uppercase">{heading}</p>
		<ol class="no-scrollbar -mx-1 flex gap-2 overflow-x-auto px-1 pb-1">
			{#each safe as s, i (s.url)}
				<li class="shrink-0">
					<a
						href={s.url}
						target="_blank"
						rel="noopener noreferrer nofollow"
						class="flex w-52 flex-col gap-1 rounded-2xl bg-surface px-3 py-2.5 active:bg-surface-2"
					>
						<span class="flex items-center gap-1.5 text-[11px] font-medium text-muted">
							<span class="num grid size-4 place-items-center rounded-full bg-surface-2 text-[10px]">{i + 1}</span>
							<Globe size={12} />
							<span class="truncate">{s.host}</span>
						</span>
						<span class="line-clamp-2 text-[13px] leading-snug font-medium">{s.title}</span>
					</a>
				</li>
			{/each}
		</ol>
	</section>
{/if}
