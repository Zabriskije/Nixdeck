/** A time token from `app.css` in milliseconds, for what script times: a Svelte transition, a delay. */
export function ms(token: '--duration-fast' | '--duration-default' | '--delay-tooltip'): number {
	return parseFloat(getComputedStyle(document.documentElement).getPropertyValue(token));
}
