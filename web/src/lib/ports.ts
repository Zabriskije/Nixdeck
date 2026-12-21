import type { Port } from './api.ts';

/** A port as shown: a link to it where it takes TCP, else named with its protocol. */
export type ShownPort = { port: number; label: string; href?: string };

/**
 * The ports of one or more containers, each number once, lowest first. A link opens it on host,
 * the machine as the browser reaches it (`location.hostname`).
 */
export function shownPorts(lists: (Port[] | undefined)[], host: string): ShownPort[] {
	const byNumber = new Map<number, Set<string>>();
	for (const p of lists.flatMap((l) => l ?? [])) {
		byNumber.set(p.port, (byNumber.get(p.port) ?? new Set()).add(p.proto));
	}
	return [...byNumber]
		.sort(([a], [b]) => a - b)
		.map(([port, protos]) =>
			protos.has('tcp')
				? {
						port,
						label: String(port),
						href: `${port === 443 ? 'https' : 'http'}://${host}:${port}`
					}
				: { port, label: `${port}/${[...protos].sort().join(', ')}` }
		);
}
