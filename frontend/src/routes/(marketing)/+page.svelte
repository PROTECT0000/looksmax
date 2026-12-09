<script lang="ts">
	// Landing page placeholder (responsive, full width). Built out in Wave 1.
	import { t } from '#lib/i18n/i18n.svelte.js';
</script>

<div class="min-h-dvh bg-bg px-6 py-16 text-text">
	<h1 class="text-4xl font-semibold tracking-tight">{t('app.name')}</h1>
	<div class="mt-8 flex gap-3">
		<a class="rounded-full bg-inverse px-5 py-3 font-semibold text-inverse-text" href="/register">{t('auth.register')}</a>
		<a class="rounded-full bg-surface-2 px-5 py-3 font-semibold" href="/login">{t('auth.login')}</a>
	</div>
</div>
