// What went wrong, as the user reads it: names between backticks, shown as code.

import { meta } from './meta.ts';

/** The app itself did not answer a request. */
export const noAnswer = `${meta.name} did not answer. Check that it is running`;

/** text as a sentence: its first letter a capital, a period at its end. */
export function sentence(text: string): string {
	const whole = text.trim();
	return dotted(whole[0].toUpperCase() + whole.slice(1));
}

/**
 * What did not work and why: "Could not restart `caddy`: systemd refused." A why that only says
 * what to do (Check…, Fix…) is a sentence of its own.
 */
export function because(what: string, why: string): string {
	return /^(Check|Fix) /.test(why) ? `${what}. ${sentence(why)}` : `${what}: ${dotted(why)}`;
}

const dotted = (text: string) => (/[.!?…]$/.test(text.trim()) ? text.trim() : `${text.trim()}.`);
