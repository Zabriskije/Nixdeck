// What the Go server sends (internal/systemd, internal/metrics) and how to ask for it.

export type Unit = {
	name: string;
	description: string;
	load: string;
	active: string;
	sub: string;
	container: boolean;
};

/** Bytes per second: read and written for a disk, received and sent for a network. */
export type IO = { in: number; out: number };

export type Usage = {
	/** Share of the whole machine, in percent. */
	cpu: number;
	memory: number;
	disk?: IO;
	net?: IO;
};

export type Sample = {
	system: Usage & { memoryTotal: number; diskUsed: number; diskTotal: number; temp?: number };
	containers: Usage & { running: number; total: number };
	units: Record<string, Usage>;
};

export type SystemInfo = {
	hostname: string;
	os: string;
	kernel: string;
	cpu: string;
	cores: number;
	threads: number;
	gpu?: string;
	boot: string;
	generation?: number;
	rebuilt?: string;
	nixpkgs?: string;
};

/** What the machine is, or null where the server does not measure. */
export async function systemInfo(): Promise<SystemInfo | null> {
	const res = await fetch('/api/system');
	return res.ok ? res.json() : null;
}

export type Action = 'start' | 'stop' | 'restart';

/**
 * Asks the server to start, stop or restart a service. Resolves with null once systemd has the
 * job (the new state arrives on the event stream), or with what went wrong.
 */
export async function act(name: string, action: Action): Promise<string | null> {
	try {
		const res = await fetch(`/api/units/${encodeURIComponent(name)}/${action}`, {
			method: 'POST'
		});
		if (res.ok) return null;
		const body: { error?: string } | null = await res.json().catch(() => null);
		return body?.error ?? `error ${res.status}`;
	} catch {
		return 'the server did not answer';
	}
}
