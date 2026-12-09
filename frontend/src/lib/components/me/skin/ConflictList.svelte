<script lang="ts">
	import { ShieldCheck } from '@lucide/svelte';
	import Badge from '#lib/components/ui/Badge.svelte';
	import type { Conflict } from '#lib/api/types.js';
	import { t } from '#lib/i18n/i18n.svelte.js';

	let { conflicts }: { conflicts: Conflict[] } = $props();
	const tone = { high: 'negative', medium: 'warning', low: 'neutral' } as const;
	const order = { high: 0, medium: 1, low: 2 };
	const sorted = $derived([...conflicts].sort((a, b) => order[a.severity] - order[b.severity]));
</script>

{#if !sorted.length}
	<div class="flex items-center gap-3 rounded-[20px] bg-surface-2 p-4">
		<ShieldCheck size={20} class="shrink-0 text-positive" />
		<p class="text-[15px] font-medium">{t('me.skin.no_conflicts')}</p>
	</div>
{:else}
	<ul class="flex flex-col gap-2">
		{#each sorted as c, i (i)}
			<li class="rounded-[20px] bg-surface-2 p-4">
				<div class="flex items-start justify-between gap-3">
					<p class="text-[15px] font-semibold">{c.a} + {c.b}</p>
					<Badge tone={tone[c.severity] ?? 'neutral'}>{t(`me.skin.severity.${c.severity}`)}</Badge>
				</div>
				<p class="mt-1.5 text-[13px] leading-relaxed text-muted">{c.reason}</p>
				{#if c.advice}<p class="mt-2 text-[13px] leading-relaxed"><span class="font-semibold">{t('me.skin.advice')}</span> {c.advice}</p>{/if}
			</li>
		{/each}
	</ul>
{/if}
