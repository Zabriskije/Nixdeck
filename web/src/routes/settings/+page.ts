import { redirect } from '@sveltejs/kit';

// The settings open on their first section.
export function load() {
	redirect(307, '/settings/account');
}
