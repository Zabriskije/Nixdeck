// The containers' files: which the app may edit, asked once, and the folder's files with their
// states, asked again after a rebuild.

import { files as listFiles, folder, type Folder, type FolderFile } from './api.ts';

class Files {
	/** Each container's file in the folder, by service; null when the app has no folder. */
	paths = $state.raw<Record<string, string> | null>(null);
	/** The folder and its files; null until known, or without a folder. */
	folder = $state.raw<Folder | null>(null);
	/** The answer arrived. */
	ready = $state(false);

	#loading: Promise<void> | undefined;

	/** Asks once; resolves when the answer arrived. */
	load(): Promise<void> {
		this.#loading ??= Promise.all([
			listFiles()
				.then((paths) => (this.paths = paths))
				.catch(() => (this.paths = null)),
			this.refresh()
		]).then(() => {
			this.ready = true;
		});
		return this.#loading;
	}

	/** Asks for the folder's files again. */
	async refresh() {
		const answer = await folder();
		if (answer) this.folder = answer;
	}

	/** The container's file, when the app may edit it. */
	of(name: string): string | undefined {
		return this.paths?.[name];
	}

	/** The app has a folder, and the container is not in it. */
	outside(name: string): boolean {
		return this.paths !== null && !(name in this.paths);
	}

	/** The file of the folder a container, or a group's target, is declared in. */
	fileOf(name: string): FolderFile | undefined {
		const path = this.of(name);
		if (path) return this.folder?.files.find((f) => f.path === path);
		return this.groups.find((f) => `${f.group}.target` === name);
	}

	/** The groups the app manages, as the last rebuild made them: shown as one row each. */
	get groups(): FolderFile[] {
		return this.folder?.files.filter((f) => f.group && f.built && !f.unmanaged) ?? [];
	}

	/** The group a container is in, when the app manages it. */
	groupOf(name: string): FolderFile | undefined {
		return this.groups.find((f) => f.units.includes(name));
	}

	/** The files Disabled whose containers the system no longer has. */
	get disabled(): FolderFile[] {
		return this.folder?.files.filter((f) => f.state === 'disabled' && !f.built) ?? [];
	}
}

export const files = new Files();

/** A file's name as shown: without ".nix". */
export const fileTitle = (name: string) => name.replace(/\.nix$/, '');

/** Where a file of the folder is edited. */
export const stacksPath = (name?: string) =>
	name ? `/stacks?file=${encodeURIComponent(name)}` : '/stacks';
