<script lang="ts">
	import { goto } from '$app/navigation';
	import Header from '#lib/components/ui/Header.svelte';
	import ListGroup from '#lib/components/ui/ListGroup.svelte';
	import ListRow from '#lib/components/ui/ListRow.svelte';
	import Radio from '#lib/components/ui/Radio.svelte';
	import BottomSheet from '#lib/components/ui/BottomSheet.svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import { api, refreshSession } from '#lib/api/client.js';
	import { session } from '#lib/api/session.svelte.js';
	import type { Locale } from '#lib/api/types.js';
	import { locale, setLocale, t } from '#lib/i18n/i18n.svelte.js';
	import { setTheme, theme, type Theme } from '#lib/theme/theme.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let savingLocale = $state<Locale | null>(null);
	async function changeLocale(l: Locale) {
		if (l === locale() || savingLocale) return;
		savingLocale = l;
		const prev = locale();
		setLocale(l);
		try {
			await api.patch('/me', { locale: l });
			// The access token carries the locale used for AI output; refresh so it updates.
			await refreshSession();
			setLocale(l);
		} catch {
			setLocale(prev);
			toast.error(t('common.error'));
		} finally {
			savingLocale = null;
		}
	}

	let nameOpen = $state(false);
	let name = $state('');
	let savingName = $state(false);
	function openName() {
		name = session.user?.display_name ?? '';
		nameOpen = true;
	}
	async function saveName(e: SubmitEvent) {
		e.preventDefault();
		savingName = true;
		try {
			await api.patch('/me', { display_name: name.trim() });
			await session.reloadUser();
			nameOpen = false;
			toast.success(t('common.saved'));
		} catch {
			toast.error(t('common.error'));
		} finally {
			savingName = false;
		}
	}

	async function logout() {
		await session.logout();
		await goto('/login');
	}

	let deleteOpen = $state(false);
	let confirmText = $state('');
	let deleting = $state(false);
	const word = $derived(t('me.settings.delete_word'));
	async function deleteAccount() {
		deleting = true;
		try {
			await api.del('/me');
			await session.logout();
			await goto('/');
		} catch {
			toast.error(t('common.error'));
			deleting = false;
		}
	}
	const langs: { value: Locale; label: string }[] = [
		{ value: 'id', label: 'Bahasa Indonesia' },
		{ value: 'en', label: 'English' }
	];
	const themes: Theme[] = ['dark', 'light'];
</script>

<Header title={t('me.settings.title')} back="/me" />

<div class="flex flex-col gap-6">
	<ListGroup title={t('me.settings.profile')}>
		<ListRow title={t('auth.name')} subtitle={session.user?.display_name || t('me.no_name')} onclick={openName} />
		<ListRow title={t('auth.email')} subtitle={session.user?.email} />
	</ListGroup>

	<section>
		<h2 class="mb-2 px-1 text-[13px] font-medium text-muted">{t('me.settings.language')}</h2>
		<div role="radiogroup" aria-label={t('me.settings.language')} class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
			{#each langs as l (l.value)}
				<Radio checked={locale() === l.value} label={l.label} onselect={() => changeLocale(l.value)} />
			{/each}
		</div>
		<p class="mt-2 px-1 text-xs text-subtle">{t('me.settings.language_hint')}</p>
	</section>

	<section>
		<h2 class="mb-2 px-1 text-[13px] font-medium text-muted">{t('me.settings.theme')}</h2>
		<div role="radiogroup" aria-label={t('me.settings.theme')} class="divide-y divide-border overflow-hidden rounded-[var(--radius-card)] bg-surface">
			{#each themes as th (th)}
				<Radio checked={theme() === th} label={t(`me.settings.theme_${th}`)} onselect={() => setTheme(th)} />
			{/each}
		</div>
	</section>

	<ListGroup title={t('me.settings.account')}>
		<ListRow title={t('auth.logout')} onclick={logout} chevron={false} />
		<ListRow title={t('me.settings.delete')} danger onclick={() => ((confirmText = ''), (deleteOpen = true))} chevron={false} />
	</ListGroup>
</div>

<BottomSheet bind:open={nameOpen} title={t('me.settings.edit_name')}>
	<form class="flex flex-col gap-4 pt-2" onsubmit={saveName}>
		<FormField label={t('auth.name')} id="display-name">
			<input id="display-name" class="field" bind:value={name} maxlength={60} autocomplete="name" required />
		</FormField>
		<Button type="submit" block loading={savingName}>{t('common.save')}</Button>
	</form>
</BottomSheet>

<BottomSheet bind:open={deleteOpen} title={t('me.settings.delete')} description={t('me.settings.delete_body')}>
	<div class="flex flex-col gap-4 pt-2">
		<FormField label={t('me.settings.delete_confirm', { word })} id="delete-confirm">
			<input id="delete-confirm" class="field" bind:value={confirmText} autocomplete="off" autocapitalize="characters" />
		</FormField>
		<Button variant="danger" block loading={deleting} disabled={confirmText.trim().toUpperCase() !== word.toUpperCase()} onclick={deleteAccount}>
			{t('me.settings.delete_action')}
		</Button>
		<Button variant="ghost" block onclick={() => (deleteOpen = false)}>{t('common.cancel')}</Button>
	</div>
</BottomSheet>
