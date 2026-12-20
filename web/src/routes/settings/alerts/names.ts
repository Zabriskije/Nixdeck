import type { AlertService } from '#lib/api.ts';

/** What a channel is called until a name is written: where a webhook goes, the scheme of a custom
 * URL capitalized, else the service; numbered when another channel has it. */
export function defaultName(
	service: AlertService,
	fields: Record<string, string>,
	taken: string[]
): string {
	const url = fields.url?.trim() ?? '';
	let base = service.label;
	if (service.id === 'generic' && URL.canParse(url)) base = new URL(url).hostname || base;
	const scheme = /^([a-z][\w-]*)[+:]/i.exec(url)?.[1];
	if (service.id === 'custom' && scheme) base = scheme[0].toUpperCase() + scheme.slice(1);
	const used = new Set(taken.map((n) => n.toLowerCase()));
	let name = base;
	for (let n = 2; used.has(name.toLowerCase()); n++) name = `${base} ${n}`;
	return name;
}
