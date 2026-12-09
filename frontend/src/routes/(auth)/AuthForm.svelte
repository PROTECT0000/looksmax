<script lang="ts">
	import { goto } from '$app/navigation';
	import Button from '#lib/components/ui/Button.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { session } from '#lib/api/session.svelte.js';
	import { locale, t } from '#lib/i18n/i18n.svelte.js';

	let { mode }: { mode: 'login' | 'register' } = $props();
	let email = $state('');
	let password = $state('');
	let name = $state('');
	let error = $state('');
	let loading = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		loading = true;
		try {
			if (mode === 'login') await session.login(email, password);
			else await session.register(email, password, name, locale());
			await goto(session.user?.onboarding_completed_at ? '/today' : '/onboarding/1');
		} catch (err) {
			error = err instanceof ApiError ? err.message : t('common.error');
		} finally {
			loading = false;
		}
	}

	const input = 'h-12 w-full rounded-2xl bg-surface-2 px-4 text-[15px] outline-none placeholder:text-subtle focus:ring-2 focus:ring-border';
</script>

<div class="flex min-h-[80dvh] flex-col justify-center">
	<h1 class="mb-8 text-3xl font-semibold tracking-tight">{t(mode === 'login' ? 'auth.login' : 'auth.register')}</h1>
	<form class="flex flex-col gap-3" onsubmit={submit}>
		{#if mode === 'register'}
			<input class={input} placeholder={t('auth.name')} bind:value={name} autocomplete="name" />
		{/if}
		<input class={input} type="email" placeholder={t('auth.email')} bind:value={email} autocomplete="email" required />
		<input
			class={input}
			type="password"
			placeholder={t('auth.password')}
			bind:value={password}
			autocomplete={mode === 'login' ? 'current-password' : 'new-password'}
			minlength={8}
			required
		/>
		{#if error}<p class="text-sm text-negative" role="alert">{error}</p>{/if}
		<Button type="submit" block {loading} class="mt-2">{t(mode === 'login' ? 'auth.login' : 'auth.register')}</Button>
	</form>
	<p class="mt-6 text-center text-sm text-muted">
		{#if mode === 'login'}
			{t('auth.no_account')} <a class="font-semibold text-text" href="/register">{t('auth.register')}</a>
		{:else}
			{t('auth.have_account')} <a class="font-semibold text-text" href="/login">{t('auth.login')}</a>
		{/if}
	</p>
</div>
