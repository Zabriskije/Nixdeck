/**
 * Puts text on the clipboard. Browsers allow the clipboard only over https or to localhost; over
 * plain http to an address it goes through a hidden field instead.
 */
export async function copy(text: string): Promise<boolean> {
	if (navigator.clipboard && isSecureContext) {
		try {
			await navigator.clipboard.writeText(text);
			return true;
		} catch {
			// Refused: try the old way.
		}
	}
	const field = document.createElement('textarea');
	field.value = text;
	field.setAttribute('readonly', '');
	field.style.position = 'fixed';
	field.style.opacity = '0';
	document.body.append(field);
	field.select();
	const done = document.execCommand('copy');
	field.remove();
	return done;
}
