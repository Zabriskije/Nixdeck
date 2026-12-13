// Which containers' files the app may edit, asked once.

import { files as listFiles } from './api.ts';

class Files {
	/** Each editable container's file, by service; null when the app has no folder for them. */
	paths = $state.raw<Record<string, string> | null>(null);
	/** The answer arrived. */
	ready = $state(false);

	#asked = false;

	load() {
		if (this.#asked) return;
		this.#asked = true;
		listFiles()
			.then((paths) => (this.paths = paths))
			.catch(() => (this.paths = null))
			.finally(() => (this.ready = true));
	}

	/** The container's file, when the app may edit it. */
	of(name: string): string | undefined {
		return this.paths?.[name];
	}

	/** The app has a folder, and the container is not in it. */
	outside(name: string): boolean {
		return this.paths !== null && !(name in this.paths);
	}
}

export const files = new Files();
