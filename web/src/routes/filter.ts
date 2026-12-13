// The containers' filter field, which the header's Search button and ⌘K / Ctrl+K reach.

export const filterId = 'service-filter';

export function focusFilter() {
	document.getElementById(filterId)?.focus();
}
