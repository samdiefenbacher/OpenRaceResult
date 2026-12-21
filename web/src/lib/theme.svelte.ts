// Light / dark / follow-the-system theme, remembered per browser.
export type ThemeChoice = 'system' | 'light' | 'dark';

const KEY = 'orr-theme';
const media = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)') : null;

function read(): ThemeChoice {
	try {
		const v = localStorage.getItem(KEY);
		if (v === 'light' || v === 'dark') return v;
	} catch {}
	return 'system';
}

export const theme = $state({ choice: read() });

export function applyTheme() {
	const dark = theme.choice === 'dark' || (theme.choice === 'system' && !!media?.matches);
	document.documentElement.dataset.theme = dark ? 'dark' : 'light';
}

export function setTheme(choice: ThemeChoice) {
	theme.choice = choice;
	try {
		localStorage.setItem(KEY, choice);
	} catch {}
	applyTheme();
}

media?.addEventListener('change', applyTheme);
