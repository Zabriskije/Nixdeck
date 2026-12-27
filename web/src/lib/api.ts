// What the Go server sends (internal/systemd, internal/metrics) and how to ask for it.

import { because, noAnswer, sentence } from './errors.ts';
import { take } from './initial.ts';
import { session } from './session.svelte.ts';

/** fetch, for the API: a 401 means the sign-in ran out, and the login page comes back. */
async function request(path: string, init?: RequestInit): Promise<Response> {
	const res = await fetch(path, init);
	if (res.status === 401) session.expired();
	return res;
}

/** What went wrong, from an answer that is not ok. */
async function failure(res: Response): Promise<string> {
	const body: { error?: string } | null = await res.json().catch(() => null);
	return body?.error ?? `error ${res.status}`;
}

/** What the server refused and, when it names one, the field to correct. */
export type Refusal = { error: string; field?: string; status?: number };

/** Sends body as JSON, if any: what the server answered (null: nothing), or why it refused. */
async function exchange<T>(
	method: string,
	path: string,
	body?: unknown
): Promise<{ answer: T | null; refusal?: undefined } | { refusal: Refusal }> {
	try {
		const res = await request(path, {
			method,
			...(body === undefined
				? {}
				: { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
		});
		const answer = await res.json().catch(() => null);
		if (res.ok) return { answer };
		const refusal: Partial<Refusal> | null = answer;
		return {
			refusal: {
				error: refusal?.error ?? `error ${res.status}`,
				field: refusal?.field,
				status: res.status
			}
		};
	} catch {
		return { refusal: { error: noAnswer } };
	}
}

/** exchange, with only what went wrong: null when done. */
async function send(method: string, path: string, body?: unknown): Promise<Refusal | null> {
	return (await exchange(method, path, body)).refusal ?? null;
}

/** send, with only what went wrong. */
async function write(method: string, path: string, body?: unknown): Promise<string | null> {
	return (await send(method, path, body))?.error ?? null;
}

export type Unit = {
	name: string;
	description: string;
	load: string;
	active: string;
	sub: string;
	/** The containers' services it needs (`dependsOn`): systemd starts them with it, and stops and restarts it with them. */
	needs?: string[];
};

/** Bytes per second: read and written for a disk, received and sent for a network. */
export type IO = { in: number; out: number };

/** Both ways of a flow together. */
export function flow(io?: IO): number | undefined {
	return io ? io.in + io.out : undefined;
}

/**
 * Several containers' numbers together, those not running left out; a disk or net one of them has
 * not got is unknown for all. Undefined when none has numbers.
 */
export function sumUsage(list: (Usage | undefined)[]): Usage | undefined {
	const known = list.filter((u) => u !== undefined);
	if (!known.length) return undefined;
	const io = (get: (u: Usage) => IO | undefined): IO | undefined => {
		const all = known.map(get);
		if (all.some((x) => !x)) return undefined;
		return all.reduce<IO>((a, x) => ({ in: a.in + (x?.in ?? 0), out: a.out + (x?.out ?? 0) }), {
			in: 0,
			out: 0
		});
	};
	return {
		cpu: known.reduce((a, u) => a + u.cpu, 0),
		memory: known.reduce((a, u) => a + u.memory, 0),
		disk: io((u) => u.disk),
		net: io((u) => u.net)
	};
}

export type Usage = {
	/** Share of the whole machine, in percent. */
	cpu: number;
	memory: number;
	disk?: IO;
	net?: IO;
};

/** What a reading has no number for; a missing disk or net is unknown too. */
export type Unknown = 'cpu' | 'memory' | 'space';

/** One moment of the last hour, for the charts. `t` is milliseconds since 1970. */
export type Point = {
	t: number;
	system: Usage;
	temp?: number;
	unknown?: Unknown[];
	containers: Usage;
	/** Each container, by its service's name. */
	units?: Record<string, Usage>;
	/** The containers not running then, by their service's name, with systemd's state. */
	states?: Record<string, string>;
};

export type Sample = {
	t: number;
	system: Usage & {
		memoryTotal: number;
		diskUsed: number;
		diskTotal: number;
		/** The processor's, or the hottest sensor's when none is the processor's. */
		temp?: number;
		/** That sensor's critical temperature, or its highest. */
		tempLimit?: number;
		unknown?: Unknown[];
	};
	containers: Usage & { running: number; total: number };
	units: Record<string, Usage>;
	/**
	 * Running containers with no numbers, by their service's name, and why: Docker or Podman did not
	 * answer, or neither knows the container.
	 */
	unmeasured?: Record<string, 'engine' | 'unknown'>;
	/** The containers not running, by their service's name, with systemd's state. */
	states?: Record<string, string>;
	/** The running containers with a health check, by their service's name. */
	health?: Record<string, Health>;
	/** The running containers that publish ports on the machine, by their service's name. */
	ports?: Record<string, Port[]>;
	/** The running containers' networks, by their service's name. */
	networks?: Record<string, string[]>;
	/** When each running container started, by its service's name. */
	started?: Record<string, string>;
	/** Docker and Podman when there but not answering. */
	engines?: EngineProblem[];
};

/** A port a container publishes on the machine. */
export type Port = { port: number; proto: 'tcp' | 'udp' | 'sctp' };

/** A container's health check; output, only while unhealthy, is the last line its latest check printed. */
export type Health = {
	status: 'starting' | 'healthy' | 'unhealthy';
	output?: string;
};

/** An engine that did not answer: no right to its socket, nothing answering on it, or else. */
export type EngineProblem = {
	engine: 'docker' | 'podman';
	/** Whose engine it is, for a rootless Podman. */
	user?: string;
	socket: string;
	/** The services whose containers it runs. */
	units: string[];
	why: 'denied' | 'stopped' | 'failed';
	error?: string;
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
	const seeded = take('system');
	if (seeded) return seeded;
	const res = await request('/api/system');
	return res.ok ? res.json() : null;
}

export type Action = 'start' | 'stop' | 'restart';

/**
 * A container's update of its image: one found, under way, or failed (with why); version is the
 * new image's, when it says one. A current one has none.
 */
export type UpdateState = {
	status: 'available' | 'updating' | 'failed';
	image: string;
	version?: string;
	error?: string;
};

/**
 * What the last check for updates found, by service; checked is when it ended, unchecked the
 * images it could not ask about, and why.
 */
export type Updates = {
	checked?: string;
	checking: boolean;
	units: Record<string, UpdateState>;
	unchecked?: { image: string; error: string }[];
};

/** An image no container needs; name is its first tag, missing for one without. With buildCache, an
 *  engine's build cache instead. */
export type Prunable = {
	id: string;
	engine: string;
	/** Whose engine it is, for a rootless Podman. */
	user?: string;
	name?: string;
	size: number;
	buildCache?: boolean;
};

/** Starts a check for updates; resolves with what went wrong, if anything. */
export async function checkUpdates(): Promise<string | null> {
	return write('POST', '/api/updates/check');
}

/** Starts a container's update; resolves with what went wrong, if anything. */
export async function updateImage(name: string): Promise<string | null> {
	try {
		const res = await request(`/api/units/${encodeURIComponent(name)}/update`, { method: 'POST' });
		// 409: none left to take, as it was taken meanwhile: what was asked is done.
		return res.ok || res.status === 409 ? null : failure(res);
	} catch {
		return noAnswer;
	}
}

/** The images no container needs, or what went wrong. */
export async function prunable(): Promise<Prunable[] | string> {
	try {
		const res = await request('/api/images/prunable');
		return res.ok ? res.json() : failure(res);
	} catch {
		return noAnswer;
	}
}

/** Removes the images named, those still unneeded; resolves with what went wrong, as a sentence, if
 *  anything. */
export async function prune(ids: string[]): Promise<string | null> {
	const refused = await send('POST', '/api/images/prune', { ids });
	if (!refused) return null;
	// 409: it says itself which it left, and why.
	return refused.status === 409
		? sentence(refused.error)
		: because('Could not clean up the images', refused.error);
}

/**
 * Asks the server to start, stop or restart a service. Resolves with null once systemd has the
 * job (the new state arrives on the event stream), or with what went wrong.
 */
export async function act(name: string, action: Action): Promise<string | null> {
	return write('POST', `/api/units/${encodeURIComponent(name)}/${action}`);
}

/** A browser signed in to this machine. */
export type SessionView = {
	id: string;
	browser: string;
	/** Where it was last used from. */
	ip: string;
	created: string;
	lastSeen: string;
	/** The browser asking. */
	current: boolean;
};

/** The browsers signed in, the most recently used first; null if the server did not say. */
export async function sessions(): Promise<SessionView[] | null> {
	try {
		const res = await request('/api/sessions');
		return res.ok ? res.json() : null;
	} catch {
		return null;
	}
}

/** How long a session may go unused: access ends it when the browser has no page open. */
export type Timeout = 'access' | '1h' | '6h' | '12h' | '1d' | '1w' | '30d';

/** The chosen timeout; null if the server did not say. */
export async function sessionTimeout(): Promise<Timeout | null> {
	try {
		const res = await request('/api/sessions/timeout');
		return res.ok ? (await res.json()).timeout : null;
	} catch {
		return null;
	}
}

/** Something the app does by itself, every day at at (04:30) on the machine's clock. */
export type Daily = { on: boolean; at: string };

/** Whether an update deletes the image it replaced and a clean up the build cache, both by hand or
 * not, and when the images update and are cleaned up by themselves. */
export type Schedule = {
	removeReplaced: boolean;
	removeBuildCache: boolean;
	update: Daily;
	prune: Daily;
};

export async function updatesSchedule(): Promise<Schedule | null> {
	try {
		const res = await request('/api/updates/schedule');
		return res.ok ? await res.json() : null;
	} catch {
		return null;
	}
}

/** Chooses it. Resolves with null once done, or with what went wrong. */
export function setUpdatesSchedule(schedule: Schedule): Promise<string | null> {
	return write('PUT', '/api/updates/schedule', schedule);
}

/** Chooses the timeout. Resolves with null once done, or with what went wrong. */
export function setSessionTimeout(timeout: Timeout): Promise<string | null> {
	return write('PUT', '/api/sessions/timeout', { timeout });
}

/** Signs one browser out. Resolves with null once done, or with what went wrong. */
export function endSession(id: string): Promise<string | null> {
	return write('DELETE', `/api/sessions/${encodeURIComponent(id)}`);
}

/** The containers' files the app may edit, by service; null when it has no folder for them. */
export async function files(): Promise<Record<string, string> | null> {
	const res = await request('/api/files');
	return res.ok ? (await res.json()).files : null;
}

/** Whether a file's containers start at boot, only by hand, or exist at all. A rebuild applies it. */
export type FileState = 'autostart' | 'manual' | 'disabled';

/** A file of the containers' folder, as the last rebuild found it (internal/nixos File). */
export type FolderFile = {
	name: string;
	path: string;
	state: FileState;
	/** The last rebuild imported it, so what follows is known. */
	built: boolean;
	containers: string[];
	/** The containers' services. */
	units: string[];
	/** Its target, without `.target`, when the file is a group. */
	group?: string;
	/** Why the app may not change its state. */
	unmanaged?: Unmanaged;
	/** The file says itself whether its containers start at boot (`autoStart`): only Disabled is the app's to choose. */
	ownStart?: FileState;
	dependsOutside?: string[];
	/** The containers outside the file that need its containers. */
	dependents?: Dependent[];
};

/**
 * Why the app may not change a file's state, with the names that show it (internal/nixos
 * Unmanaged). file is a file of the folder; none when outside it.
 */
export type Unmanaged = {
	reason: 'conditional' | 'shared' | 'dependsOutside' | 'groups' | 'notInGroup' | 'noGroup';
	mk?: string;
	container?: string;
	needs?: string;
	group?: string;
	file?: string;
};

/** A container needing one of a file's containers, with its file in the folder, if there. */
export type Dependent = { name: string; file?: string };

/** The folder, its files and the last rebuild. */
export type Folder = { folder: string; files: FolderFile[]; rebuild: Run };

/** The containers' folder and its files; null when the app has none, or it did not answer. */
export async function folder(): Promise<Folder | null> {
	try {
		const res = await request('/api/folder');
		return res.ok ? res.json() : null;
	} catch {
		return null;
	}
}

/** A file of the folder, by its name, or what went wrong, as a sentence. */
export async function readFolderFile(name: string): Promise<{ content: string } | string> {
	try {
		const res = await request(`/api/folder/${encodeURIComponent(name)}`);
		if (res.ok) return res.json();
		const why = await failure(res);
		return res.status === 404 ? sentence(why) : because(`Could not read \`${name}\``, why);
	} catch {
		return because(`Could not read \`${name}\``, noAnswer);
	}
}

/** What is wrong in a Nix file's text, and where (lines and columns count from 1). */
export type Problem = { line: number; column: number; message: string };

/** Checks a Nix file's text: what is wrong in it, null when nothing, undefined when it could not
 * be checked. */
export async function checkNix(content: string): Promise<Problem | null | undefined> {
	try {
		const res = await request('/api/check', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ content })
		});
		return res.ok ? (await res.json()).problem : undefined;
	} catch {
		return undefined;
	}
}

/** A Docker Compose file's text as a Nix file, named as the file it goes in unless the text names
 *  its project: the Nix text, or why it cannot be. */
export async function convertCompose(
	content: string,
	name: string
): Promise<{ content: string } | string> {
	try {
		const res = await request('/api/convert', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ content, name })
		});
		return res.ok ? res.json() : failure(res);
	} catch {
		return noAnswer;
	}
}

/** A rebuild of the system: how it went and when it started (ms since 1970, 0: never). */
export type Run = { state: 'idle' | 'running' | 'succeeded' | 'failed'; started: number };

/** New texts and states for files of the folder, by name. */
export type Changes = {
	files: Record<string, string>;
	states: Record<string, FileState>;
	/** Files to create, their text in files: Autostart. */
	create: string[];
	/** Files to delete: they take no text or state then. */
	delete: string[];
};

/** Writes the changes, all or none, then starts a rebuild; the run once it is going, or what
 * went wrong, as a sentence. */
export async function startRebuild(changes: Changes): Promise<Run | string> {
	try {
		const res = await request('/api/rebuild', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(changes)
		});
		if (res.ok) return res.json();
		const why = await failure(res);
		// 500: the changes were not written, so there was nothing to rebuild.
		return res.status === 500 ? sentence(why) : because('Could not rebuild', why);
	} catch {
		return because('Could not rebuild', noAnswer);
	}
}

/** One thing a kind of channel asks for. A secret is never sent back: empty keeps the one there. */
export type AlertField = {
	key: string;
	label: string;
	placeholder?: string;
	hint?: string;
	secret?: boolean;
	optional?: boolean;
};

/** A kind of channel: what its form asks, what it needs first (`note`) and where to read more. */
export type AlertService = {
	id: string;
	label: string;
	note?: string;
	docs?: string;
	fields: AlertField[];
};

/** A channel alerts go to. */
export type AlertChannel = {
	id: string;
	name: string;
	service: string;
	label: string;
	destination: string;
	fields?: Record<string, string>;
	/** The secret fields that are set. */
	secrets?: string[];
	/** Those of them the app does not change: the settings' file says where they are. */
	locked?: string[];
	/** Why the last alert through it failed. */
	error?: string;
};

/** A number of the machine's that alerts above a percent (the temperature: °C), for some
 * minutes. */
export type Threshold = { on: boolean; above: number; minutes: number };

/** A container that restarted by itself as many times in some minutes. */
export type Restarts = { on: boolean; times: number; minutes: number };

export type AlertEvents = {
	failed: boolean;
	unhealthy: boolean;
	updateFound: boolean;
	updateFailed: boolean;
	signIn: boolean;
	cpu: Threshold;
	memory: Threshold;
	temp: Threshold;
	disk: Threshold;
	restarts: Restarts;
};

/** temp: the machine reads a temperature; tempLimit: its sensor's, when it says one. */
export type Alerts = {
	channels: AlertChannel[];
	events: AlertEvents;
	services: AlertService[];
	temp: boolean;
	tempLimit?: number;
};

/** A container's address as the user reaches it; without a text it shows as an icon. */
export type ContainerLink = { url: string; text?: string };

/** What shows after the containers' names: `internal/settings`' Containers. */
export type ContainersShown = {
	showPorts: boolean;
	/** Ports and links open in a new tab. */
	newTab: boolean;
	/** By service. */
	links: Record<string, ContainerLink>;
};

/** How the settings' file is: `internal/settings`' State. */
export type SettingsState = {
	/** Changes when the file changed the settings. */
	version: number;
	/** The NixOS configuration sets them, and the app does not change them. */
	managed?: boolean;
	/** Why it is not valid, names between backticks. */
	problem?: { line?: number; text: string };
	/** Not valid since the app started: the settings are the defaults, not the last valid ones. */
	defaults?: boolean;
	/** The alerts' channels that cannot send for their secret. */
	channels?: { channel: string; text: string }[];
};

/** The alerts' settings; null if the server did not say. */
export async function alerts(): Promise<Alerts | null> {
	try {
		const res = await request('/api/alerts');
		return res.ok ? await res.json() : null;
	} catch {
		return null;
	}
}

/** What a channel's form sends: its ID when it changes one, or when a test reuses its secrets. */
export type ChannelDraft = {
	id?: string;
	name?: string;
	service: string;
	fields: Record<string, string>;
};

/** Keeps a channel, new or changed. Resolves with null once kept, or with what went wrong. */
export function saveChannel(c: ChannelDraft): Promise<Refusal | null> {
	return c.id
		? send('PUT', `/api/alerts/channels/${encodeURIComponent(c.id)}`, c)
		: send('POST', '/api/alerts/channels', c);
}

export function deleteChannel(id: string): Promise<Refusal | null> {
	return send('DELETE', `/api/alerts/channels/${encodeURIComponent(id)}`);
}

/** Sends a test message: to a kept channel by its ID, or to a form's fields before they are kept. */
export function testChannel(c: { id: string } | ChannelDraft): Promise<Refusal | null> {
	return send('POST', '/api/alerts/test', c);
}

/** Chooses what alerts. Resolves with null once done, or with what went wrong. */
export function setAlertEvents(events: AlertEvents): Promise<string | null> {
	return write('PUT', '/api/alerts/events', events);
}

/** Turns the alerts of containers' services off, or back on. Resolves with null once kept, or with what went wrong. */
export function setMuted(units: string[], muted: boolean): Promise<string | null> {
	return write('PUT', '/api/alerts/muted', { units, muted });
}

/** Chooses what shows after the containers' names; the links stay. Resolves with null once kept, or with what went wrong. */
export function setContainersShown(s: Omit<ContainersShown, 'links'>): Promise<string | null> {
	const { showPorts, newTab } = s;
	return write('PUT', '/api/containers', { showPorts, newTab });
}

/** Keeps a container's link, or with null removes it: all that is kept then, or what was refused. */
export function setLink(unit: string, link: ContainerLink | null) {
	const path = `/api/units/${encodeURIComponent(unit)}/link`;
	return link
		? exchange<ContainersShown>('PUT', path, link)
		: exchange<ContainersShown>('DELETE', path);
}
