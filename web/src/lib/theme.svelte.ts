// Light, dark, or the system's. src/app.html applies the saved one before the first paint.

export type Theme = 'light' | 'dark' | 'system';
const order: Theme[] = ['system', 'dark', 'light'];

function saved(): Theme {
	const value = localStorage.getItem('theme');
	return value === 'light' || value === 'dark' ? value : 'system';
}

class ThemeChoice {
	current = $state<Theme>(saved());

	/** Moves to the next theme, as the header's button does. */
	next() {
		this.current = order[(order.indexOf(this.current) + 1) % order.length];
		if (this.current === 'system') localStorage.removeItem('theme');
		else localStorage.setItem('theme', this.current);
		document.documentElement.style.colorScheme = this.current === 'system' ? '' : this.current;
		for (const bar of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
			const scheme = `(prefers-color-scheme: ${bar.dataset.theme})`;
			if (this.current === 'system') bar.media = scheme;
			else bar.media = bar.dataset.theme === this.current ? 'all' : 'not all';
		}
	}
}

export const theme = new ThemeChoice();
