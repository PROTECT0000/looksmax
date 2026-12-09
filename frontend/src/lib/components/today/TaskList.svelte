<script lang="ts">
	// Today's checklist grouped by slot. Tapping a row toggles completion (the parent handles API + rollback).
	import { Check, Droplets, Dumbbell, Leaf, Scissors, Smile, SprayCan, Utensils } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Slot, Task, TaskModule } from '#lib/api/types.js';

	type TodayTask = Task & { completed: boolean };
	let { tasks, ontoggle }: { tasks: TodayTask[]; ontoggle: (task: TodayTask) => void } = $props();

	const slots: Slot[] = ['am', 'pm', 'anytime'];
	const groups = $derived(slots.map((s) => ({ slot: s, items: tasks.filter((x) => x.slot === s) })).filter((g) => g.items.length));
	const icons: Record<TaskModule, typeof Check> = {
		skin: Droplets,
		hair: Scissors,
		nutrition: Utensils,
		workout: Dumbbell,
		face: Smile,
		lifestyle: Leaf,
		grooming: SprayCan
	};
	const done = $derived(tasks.filter((x) => x.completed).length);
	// Tasks toggled during this visit animate their checkmark.
	let popped = $state<Record<string, boolean>>({});
</script>

<div class="flex flex-col gap-4">
	<div class="flex items-center gap-3">
		<div class="h-1.5 flex-1 overflow-hidden rounded-full bg-surface-3">
			<div
				class="h-full rounded-full bg-text transition-[width] duration-500 ease-[var(--ease-out-quint)]"
				style:width="{tasks.length ? (done / tasks.length) * 100 : 0}%"
			></div>
		</div>
		<span class="num text-[13px] font-medium text-muted">{t('today.tasks.progress', { done, total: tasks.length })}</span>
	</div>
	{#each groups as g (g.slot)}
		<div>
			<h3 class="mb-1 text-xs font-medium text-subtle">{t(`today.slot.${g.slot}`)}</h3>
			<ul class="-mx-2 flex flex-col">
				{#each g.items as task (task.id)}
					{@const Icon = icons[task.module] ?? Check}
					<li>
						<button
							type="button"
							role="checkbox"
							aria-checked={task.completed}
							class="flex min-h-14 w-full items-center gap-3 rounded-2xl px-2 py-2 text-left transition-colors active:bg-surface-2"
							onclick={() => {
								popped[task.id] = true;
								ontoggle(task);
							}}
						>
							<span
								class="grid size-7 shrink-0 place-items-center rounded-full transition-colors duration-200 {task.completed
									? 'bg-positive text-black'
									: 'ring-2 ring-surface-3 ring-inset'}"
							>
								{#if task.completed}
									<span class={popped[task.id] ? 'animate-pop' : ''}><Check size={16} strokeWidth={3} /></span>
								{/if}
							</span>
							<span class="min-w-0 flex-1">
								<span class="block text-[15px] leading-snug font-medium transition-colors {task.completed ? 'text-muted line-through decoration-subtle' : ''}">
									{task.title}
								</span>
								{#if task.description}
									<span class="mt-0.5 line-clamp-1 block text-[13px] text-muted">{task.description}</span>
								{/if}
							</span>
							<span class="flex shrink-0 items-center gap-1.5 text-muted">
								<span class="num text-xs font-medium">+{task.xp}</span>
								<Icon size={16} strokeWidth={1.8} aria-hidden="true" />
							</span>
						</button>
					</li>
				{/each}
			</ul>
		</div>
	{/each}
</div>
