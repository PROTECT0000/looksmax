<script lang="ts">
	import { goto } from '$app/navigation';
	import { Eye, EyeOff } from '@lucide/svelte';
	import Button from '#lib/components/ui/Button.svelte';
	import FormField from '#lib/components/ui/FormField.svelte';
	import SegmentedControl from '#lib/components/ui/SegmentedControl.svelte';
	import Logo from '#lib/components/brand/Logo.svelte';
	import { ApiError } from '#lib/api/client.js';
	import { session } from '#lib/api/session.svelte.js';
	import { locale, setLocale, t } from '#lib/i18n/i18n.svelte.js';
	import type { Locale } from '#lib/api/types.js';

	let { mode }: { mode: 'login' | 'register' } = $props();
	let email = $state('');
	let password = $state('');
	let name = $state('');
	let error = $state('');
	let loading = $state(false);
	let showPassword = $state(false);
	let lang = $state<Locale>(locale());

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		loading = true;
		try {
			if (mode === 'login') await session.login(email, password);
			else await session.register(email, password, name, locale());
			await goto(session.user?.onboarding_completed_at ? '/today' : `/onboarding/${Math.min(8, (session.user?.onboarding_step ?? 0) + 1)}`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) error = t('auth.invalid');
			else if (!navigator.onLine) error = t('common.offline');
			else error = err instanceof ApiError && err.status < 500 ? err.message : t('common.error');
		} finally {
			loading = false;
		}
	}
</script>

<div class="flex min-h-[calc(100dvh-48px)] flex-col">
	<div class="flex h-14 items-center justify-between">
		<a href="/" aria-label="Looksmax"><Logo size={28} /></a>
		<SegmentedControl
			size="sm"
			class="w-[96px]"
			label={t('landing.language')}
			options={[
				{ value: 'en', label: 'EN' },
				{ value: 'id', label: 'ID' }
			]}
			bind:value={lang}
			onchange={(v) => setLocale(v)}
		/>
	</div>

	<div class="flex flex-1 flex-col justify-center py-8">
		<h1 class="text-[32px] leading-[1.05] font-semibold tracking-[-0.03em]">
			{t(mode === 'login' ? 'auth.login_title' : 'auth.register_title')}
		</h1>
		<p class="mt-2 text-[15px] leading-relaxed text-muted">{t(mode === 'login' ? 'auth.login_sub' : 'auth.register_sub')}</p>

		<form class="mt-8 flex flex-col gap-4" onsubmit={submit} novalidate={false}>
			{#if mode === 'register'}
				<FormField label={t('auth.name')} id="auth-name">
					<input id="auth-name" class="field" bind:value={name} autocomplete="name" required maxlength={60} />
				</FormField>
			{/if}
			<FormField label={t('auth.email')} id="auth-email">
				<input id="auth-email" class="field" type="email" bind:value={email} autocomplete="email" inputmode="email" required />
			</FormField>
			<FormField label={t('auth.password')} id="auth-password" hint={mode === 'register' ? t('auth.password_hint') : undefined}>
				<div class="relative">
					<input
						id="auth-password"
						class="field pr-12"
						type={showPassword ? 'text' : 'password'}
						bind:value={password}
						autocomplete={mode === 'login' ? 'current-password' : 'new-password'}
						minlength={8}
						required
					/>
					<button
						type="button"
						class="absolute top-0 right-0 grid size-12 place-items-center text-muted"
						aria-label={t('auth.password')}
						aria-pressed={showPassword}
						onclick={() => (showPassword = !showPassword)}
					>
						{#if showPassword}<EyeOff size={18} />{:else}<Eye size={18} />{/if}
					</button>
				</div>
			</FormField>
			{#if error}<p class="rounded-2xl bg-surface px-4 py-3 text-sm text-negative" role="alert">{error}</p>{/if}
			<Button type="submit" block size="lg" {loading} class="mt-2">{t(mode === 'login' ? 'auth.login' : 'auth.register')}</Button>
		</form>
	</div>

	<p class="pb-2 text-center text-sm text-muted">
		{#if mode === 'login'}
			{t('auth.no_account')} <a class="inline-flex min-h-11 items-center font-semibold text-text" href="/register">{t('auth.register')}</a>
		{:else}
			{t('auth.have_account')} <a class="inline-flex min-h-11 items-center font-semibold text-text" href="/login">{t('auth.login')}</a>
		{/if}
	</p>
</div>
