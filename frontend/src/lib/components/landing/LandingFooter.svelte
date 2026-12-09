<script lang="ts">
	import LanguagePicker from '#lib/components/brand/LanguagePicker.svelte';
	// Landing footer: brand + newsletter form (no backend: validates, thanks with a toast, clears) and link columns.
	import { ArrowRight } from '@lucide/svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import { toast } from '#lib/components/ui/toast.svelte.js';

	let email = $state('');
	let invalid = $state(false);
	const year = new Date().getFullYear();

	function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!/^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/.test(email.trim())) {
			invalid = true;
			return;
		}
		invalid = false;
		email = '';
		toast.success(t('landing.footer_thanks'));
	}

	const columns: { title: string; links: [string, string][] }[] = [
		{
			title: 'landing.footer_col_features',
			links: [
				['landing.footer_face', '#face'],
				['landing.footer_lens', '#food-lens'],
				['landing.footer_skincare', '#plan'],
				['landing.footer_workouts', '#workout'],
				['landing.footer_coach', '#coach']
			]
		},
		{
			title: 'landing.footer_col_account',
			links: [
				['landing.footer_register', '/register'],
				['landing.footer_login', '/login']
			]
		},
		{
			title: 'landing.footer_col_resources',
			links: [
				['landing.footer_photo_guide', '#start'],
				['landing.footer_how', '#features']
			]
		},
		{
			title: 'landing.footer_col_legal',
			links: [
				['landing.footer_terms', '#'],
				['landing.footer_privacy', '#safety'],
				['landing.footer_contact', '#']
			]
		}
	];
</script>

<footer data-theme="dark" class="border-t border-white/10 bg-black text-white">
	<div class="mx-auto grid max-w-[1200px] gap-14 px-5 pt-16 pb-12 md:px-8 lg:grid-cols-[minmax(0,400px)_1fr] lg:gap-20 lg:pt-20">
		<div>
			<p class="text-[13px] font-semibold tracking-[0.42em] text-white/90">LOOKSMAX</p>
			<p class="mt-6 text-[22px] leading-tight font-bold tracking-[-0.02em] sm:text-[26px]">{t('landing.footer_tagline')}</p>
			<form class="mt-6" novalidate onsubmit={submit}>
				<label for="footer-email" class="sr-only">{t('landing.footer_email_label')}</label>
				<div class="flex items-center border-b {invalid ? 'border-negative' : 'border-white/35 focus-within:border-white'} transition-colors">
					<input
						id="footer-email"
						type="email"
						autocomplete="email"
						inputmode="email"
						placeholder={t('landing.footer_email_placeholder')}
						class="min-h-12 min-w-0 flex-1 bg-transparent text-[16px] text-white placeholder:text-white/40 focus:outline-none"
						aria-invalid={invalid || undefined}
						aria-describedby={invalid ? 'footer-email-error' : undefined}
						bind:value={email}
						oninput={() => (invalid = false)}
					/>
					<button type="submit" class="grid size-11 shrink-0 place-items-center rounded-full text-white/80 hover:text-white" aria-label={t('landing.footer_subscribe')}>
						<ArrowRight size={20} />
					</button>
				</div>
				{#if invalid}<p id="footer-email-error" class="mt-2 text-[13px] text-negative" role="alert">{t('landing.footer_invalid')}</p>{/if}
			</form>
			<div class="mt-8 -ml-3"><LanguagePicker up /></div>
			<p class="mt-4 text-[13px] text-white/45">{t('landing.footer_rights', { year })}</p>
			<p class="mt-1 text-[13px] text-white/45">{t('landing.footer')}</p>
		</div>

		<nav class="grid grid-cols-2 gap-x-6 gap-y-10 sm:grid-cols-4" aria-label={t('landing.footer_nav')}>
			{#each columns as col (col.title)}
				<div>
					<p class="text-[14px] font-bold">{t(col.title)}</p>
					<ul class="mt-4 flex flex-col gap-1">
						{#each col.links as [key, href] (key)}
							<li><a {href} class="inline-flex min-h-9 items-center text-[14px] text-white/55 transition-colors hover:text-white">{t(key)}</a></li>
						{/each}
					</ul>
				</div>
			{/each}
		</nav>
	</div>
</footer>
