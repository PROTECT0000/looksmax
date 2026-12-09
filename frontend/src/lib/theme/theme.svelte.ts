export type Theme = 'dark' | 'light';

let current = $state<Theme>(
	typeof document !== 'undefined' && document.documentElement.dataset.theme === 'light' ? 'light' : 'dark'
);

export function theme(): Theme {
	return current;
}

export function setTheme(t: Theme) {
	current = t;
	document.documentElement.dataset.theme = t;
	document.querySelector('meta[name="theme-color"]')?.setAttribute('content', t === 'dark' ? '#0B0B0C' : '#F5F5F3');
	try {
		localStorage.setItem('lm_theme', t);
	} catch {}
}
