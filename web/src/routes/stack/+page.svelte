<!-- The containers' folder: its files, each with its text and state, changed here and applied all
     together by one rebuild, which writes them first. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		readFolderFile,
		startRebuild,
		type Changes,
		type FileState,
		type FolderFile,
		type Problem,
		type Run
	} from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import GroupMark from '#lib/components/GroupMark.svelte';
	import PendingDot from '#lib/components/PendingDot.svelte';
	import FileDot from '#lib/components/FileDot.svelte';
	import InfoCard, { type Fact } from '#lib/components/InfoCard.svelte';
	import Input from '#lib/components/Input.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Select from '#lib/components/Select.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import StatePill from '#lib/components/StatePill.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { files, fileTitle, stackPath } from '#lib/files.svelte.ts';
	import {
		AlertIcon,
		ContainerFileIcon,
		ContainerIcon,
		ContainerMultiIcon,
		DeleteIcon,
		NewFileIcon,
		RebuildIcon,
		StackFolderIcon,
		UndoIcon
	} from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { neededBy, ownStart, unmanaged } from '#lib/reasons.ts';
	import Confirm from './Confirm.svelte';
	import CodeText from '#lib/components/CodeText.svelte';
	import { loadDrafts, skeleton, storeDrafts, validName, type Draft } from './drafts.ts';
	import NixEditor from './NixEditor.svelte';
	import Rebuild from './Rebuild.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});

	// Fresh on every opening: the states may have changed since. The last rebuild comes with
	// them, so its output covers the editor from the start rather than a moment after.
	(files.ready ? files.refresh() : files.load()).then(() => {
		const last = files.folder?.rebuild;
		if (run === null && (last?.state === 'running' || last?.state === 'failed')) run = last;
	});

	let drafts = $state<Record<string, Draft>>(loadDrafts());
	const created = (name: string) => !!drafts[name]?.created;
	/** The folder's files, and the new ones not created yet. */
	const list = $derived.by((): FolderFile[] => {
		const folder = files.folder;
		if (!folder) return [];
		const fresh = Object.keys(drafts)
			.filter((name) => created(name) && !folder.files.some((f) => f.name === name))
			.map((name) => ({
				name,
				path: `${folder.folder}/${name}`,
				state: 'autostart' as const,
				built: false,
				containers: [],
				units: []
			}));
		return [...folder.files, ...fresh].sort((a, b) => (a.name < b.name ? -1 : 1));
	});
	const selected = $derived(page.url.searchParams.get('file') ?? list[0]?.name);
	const file = $derived(list.find((f) => f.name === selected));
	let fileList = $state<HTMLElement>();
	// The file chosen in view in the list, a new one at its end too.
	$effect(() => {
		if (selected)
			fileList?.querySelector(`[aria-current="page"]`)?.scrollIntoView({ block: 'nearest' });
	});

	/** Each file's text on disk, once read. */
	let saved = $state<Record<string, string>>({});
	let problem = $state<string | null>(null);
	let busy = $state(false);
	/** The rebuild this page follows. */
	let run = $state<Run | null>(null);
	let outputClosed = $state(false);
	/** What is wrong in the text shown, if the check found anything. */
	let wrong = $state<Problem | null>(null);
	let restoring = $state(false);

	/** The states to choose from: only Disabled for a file that sets `autoStart` itself. */
	const states = (f: FolderFile): [FileState, string, boolean][] =>
		(
			[
				['autostart', 'Autostart'],
				['manual', 'Manual'],
				['disabled', 'Disabled']
			] as const
		).map(([v, label]) => [v, label, !!f.ownStart && v !== 'disabled']);

	/** Changes a file's draft; one left empty goes. */
	function change(name: string, patch: Draft) {
		const next: Draft = { ...drafts[name], ...patch };
		for (const k of Object.keys(next) as (keyof Draft)[]) if (next[k] === undefined) delete next[k];
		const all = { ...drafts };
		if (next.text === undefined && next.state === undefined && !next.deleted && !next.created)
			delete all[name];
		else all[name] = next;
		drafts = all;
		storeDrafts(all);
	}

	const pending = (name: string) => name in drafts;
	const deleted = (name: string) => !!drafts[name]?.deleted;
	let deleting = $state(false);

	/** Reads a file, and drops its text's draft if the file changed on disk since. */
	async function read(name: string) {
		const got = await readFolderFile(name);
		if (typeof got === 'string') {
			problem = `Could not read ${name}: ${got}`;
			return;
		}
		saved[name] = got.content;
		const draft = drafts[name];
		if (draft?.text !== undefined && draft.base !== got.content)
			change(name, { text: undefined, base: undefined });
	}

	// Only a file of the list on disk: one deleted is gone from it, one new not there yet.
	$effect(() => {
		if (file && !(file.name in saved) && !created(file.name)) read(file.name);
	});

	// Once the files are known: the drafts of files gone go, and so do the states already so.
	$effect(() => {
		if (!files.folder) return;
		for (const [name, draft] of Object.entries(drafts)) {
			const f = list.find((x) => x.name === name);
			if (draft.created) continue;
			if (!f)
				change(name, { text: undefined, base: undefined, state: undefined, deleted: undefined });
			else if (draft.state === f.state) change(name, { state: undefined });
			else if (draft.text !== undefined && !(name in saved)) read(name);
		}
	});

	const text = (name: string) => drafts[name]?.text ?? saved[name];
	function setText(name: string, value: string) {
		if (created(name)) change(name, { text: value });
		else if (value === saved[name]) change(name, { text: undefined, base: undefined });
		else change(name, { text: value, base: saved[name] });
	}

	const chosen = (f: FolderFile) => drafts[f.name]?.state ?? f.state;
	function setState(f: FolderFile, state: FileState) {
		change(f.name, { state: state === f.state ? undefined : state });
	}

	/** What stops a file's change: its state is not the app's to change, or it is Disabled or
	 *  deleted and containers in files neither Disabled nor deleted need it. */
	function blocker(f: FolderFile): string | undefined {
		const gone = deleted(f.name);
		if (!gone && f.built && f.unmanaged) return unmanaged(f.unmanaged);
		if (!gone && chosen(f) !== 'disabled') return;
		const needing = (f.dependents ?? []).filter((d) => {
			const other = d.file && list.find((x) => x.name === d.file);
			return !other || (chosen(other) !== 'disabled' && !deleted(other.name));
		});
		if (needing.length) return neededBy(needing, gone);
	}
	/** A change that would break the rebuild: the server would refuse it. */
	const blocked = $derived(
		list.some((f) => (drafts[f.name]?.state || deleted(f.name)) && blocker(f))
	);

	async function apply() {
		if (busy) return;
		busy = true;
		problem = null;
		const changes: Changes = { files: {}, states: {}, create: [], delete: [] };
		for (const [name, draft] of Object.entries(drafts)) {
			if (draft.created) {
				changes.create.push(name);
				changes.files[name] = draft.text ?? '';
			} else if (draft.deleted) changes.delete.push(name);
			else if (draft.text !== undefined) changes.files[name] = draft.text;
			if (draft.state && !draft.deleted) changes.states[name] = draft.state;
		}
		const started = await startRebuild(changes);
		busy = false;
		if (typeof started === 'string') {
			// Refused for what the folder found since: the notice says it, once known.
			await files.refresh();
			if (!blocked) problem = `Could not rebuild: ${started}`;
			return;
		}
		saved = { ...saved, ...changes.files };
		drafts = {};
		storeDrafts({});
		run = started;
		await files.refresh();
		if (selected && changes.delete.includes(selected))
			await goto(stackPath(), { replaceState: true });
		for (const name of changes.delete) delete saved[name];
	}

	// What the rebuild changed: the files Disabled, and what each declares.
	$effect(() => {
		if (run && run.state !== 'running') files.refresh();
	});

	let naming = $state(false);
	let newName = $state('');
	const newFile = $derived(`${newName.trim()}.nix`);
	/** What is wrong with the new file's name, if anything. */
	const nameProblem = $derived.by(() => {
		const name = newName.trim();
		if (!name) return;
		if (!validName.test(name)) return 'A letter, then letters, digits, `-` and `_`.';
		if (list.some((f) => f.name === newFile)) return `\`${newFile}\` is in the folder already.`;
	});

	function create() {
		const name = newName.trim();
		change(newFile, { created: true, text: skeleton(name) });
		goto(stackPath(newFile));
		newName = '';
	}

	/** Drops what a file's draft holds: a new one goes. */
	async function discard(name: string) {
		const fresh = created(name);
		change(name, {
			text: undefined,
			base: undefined,
			state: undefined,
			deleted: undefined,
			created: undefined
		});
		if (fresh) await goto(stackPath(), { replaceState: true });
	}

	const pageFacts = $derived.by((): Fact[] => {
		const facts: Fact[] = [];
		if (files.folder) facts.push({ icon: StackFolderIcon, value: files.folder.folder });
		if (run?.state === 'failed')
			facts.push({
				icon: AlertIcon,
				value: 'Last rebuild failed',
				label: outputClosed ? 'Show the output' : undefined,
				tone: 'warn',
				onclick: () => (outputClosed = false)
			});
		return facts;
	});

	const fileFacts = $derived.by((): Fact[] => {
		if (!file) return [];
		const facts: Fact[] = [{ icon: ContainerFileIcon, value: file.name, label: file.path }];
		const names = file.containers;
		// One container named as the file is the title already.
		if (names.length > 1 || (names.length === 1 && names[0] !== fileTitle(file.name)))
			facts.push({
				icon: names.length > 1 ? ContainerMultiIcon : ContainerIcon,
				value: names.join(', ')
			});
		return facts;
	});

	const choices = $derived(list.map((f): [string, string] => [f.name, fileTitle(f.name)]));
</script>

<!-- A file as the list and the choice on a narrow screen show it. -->
{#snippet fileLine(f: FolderFile)}
	<FileDot file={f} count={!f.group} />
	<span class="name ellipsis" class:deleted={deleted(f.name)}>{fileTitle(f.name)}</span>
	{#if f.group}<GroupMark file={f} />{/if}
	<StatePill state={f.state} />
	{@const notice = blocker(f)}
	{#if notice}
		<Notice text={notice} />
	{/if}
	{#if pending(f.name)}<PendingDot end deleted={deleted(f.name)} created={created(f.name)} />{/if}
{/snippet}

{#snippet fileChoice(name: string)}
	{@const f = list.find((x) => x.name === name)}
	{#if f}{@render fileLine(f)}{/if}
{/snippet}

<svelte:head><title>Stack · {meta.name}</title></svelte:head>

<main class="page fit">
	<InfoCard title="Stack Editor" facts={pageFacts} wrap>
		{#snippet end()}
			<Button
				variant="primary"
				disabled={!files.folder || busy || !!wrong || blocked || run?.state === 'running'}
				onclick={apply}
				label="Rebuild"><RebuildIcon /></Button
			>
		{/snippet}
	</InfoCard>
	{#if problem}<p class="problem">{problem}</p>{/if}

	{#if !files.ready}
		<Spinner placeholder />
	{:else if !files.folder}
		<p class="none">{meta.name} has no containers' folder.</p>
	{:else}
		<div class="body">
			<Card class="file-list">
				<Button variant="outline" class="new-file" onclick={() => (naming = true)}>
					<NewFileIcon />
					<span>New file</span>
				</Button>
				<nav aria-label="Files" bind:this={fileList}>
					{#each list as f (f.name)}
						<Button
							href={stackPath(f.name)}
							variant="ghost"
							class={f.name === selected ? 'current' : ''}
							aria-current={f.name === selected ? 'page' : undefined}
						>
							{@render fileLine(f)}
						</Button>
					{/each}
				</nav>
			</Card>
			<div class="pick">
				<span id="file-label" class="sr-only">File</span>
				<div class="choose">
					<Select
						labelledby="file-label"
						value={selected ?? null}
						options={choices}
						option={fileChoice}
						onchange={(name) => goto(stackPath(name), { reset: false })}
					/>
				</div>
				<Tooltip text="New file">
					<Button size="square" onclick={() => (naming = true)} aria-label="New file"
						><NewFileIcon /></Button
					>
				</Tooltip>
			</div>

			{#if file}
				<div class="file">
					<InfoCard
						title={fileTitle(file.name)}
						facts={fileFacts}
						notice={blocker(file) ?? (file.ownStart ? ownStart : undefined)}
						noticeTone={blocker(file) || !file.ownStart ? 'warn' : 'info'}
						level={2}
						wrap
					>
						{#snippet lead()}<FileDot {file} size="0.625rem" count={!file.group} />{/snippet}
						{#snippet after()}{#if file.group}<GroupMark {file} size="0.625rem" />{/if}<StatePill
								state={file.state}
							/>{#if pending(file.name)}<PendingDot
									size="0.625rem"
									deleted={deleted(file.name)}
									created={created(file.name)}
								/>{/if}{/snippet}
						{#snippet end()}
							<div class="controls">
								<Tooltip text="Discard the changes">
									<Button
										size="square"
										disabled={!pending(file.name)}
										onclick={() => (restoring = true)}
										aria-label="Discard the changes"><UndoIcon /></Button
									>
								</Tooltip>
								<Tooltip text="Delete the file">
									<Button
										size="square"
										disabled={deleted(file.name) || created(file.name)}
										onclick={() => (deleting = true)}
										aria-label="Delete the file"><DeleteIcon /></Button
									>
								</Tooltip>
								<div class="state">
									<span id="state-label" class="sr-only">State</span>
									<Select
										labelledby="state-label"
										value={chosen(file)}
										options={states(file)}
										disabled={deleted(file.name) ||
											created(file.name) ||
											(file.built && !!file.unmanaged)}
										onchange={(state) => setState(file, state)}
									/>
								</div>
							</div>
						{/snippet}
					</InfoCard>
					<Card class="edit-file">
						{#if !(file.name in saved) && !created(file.name)}
							<Spinner placeholder />
						{:else}
							{#key file.name}
								<NixEditor
									bind:value={() => text(file.name), (v) => setText(file.name, v)}
									bind:problem={wrong}
									readonly={deleted(file.name)}
								/>
							{/key}
						{/if}
						<Rebuild bind:run bind:closed={outputClosed} />
					</Card>
				</div>
			{/if}
		</div>
	{/if}
</main>

<Confirm
	bind:open={restoring}
	title={file && created(file.name)
		? `Discard \`${fileTitle(file.name)}\`?`
		: 'Discard the changes?'}
	text={file && created(file.name)
		? 'The new file goes: it was not created yet.'
		: "The file's text and state go back to what the last rebuild applied."}
	action="Discard"
	onconfirm={() => file && discard(file.name)}
/>

<Confirm
	bind:open={naming}
	title="New file"
	text="A container in the folder, named as the file. It is created with the next rebuild."
	action="Create"
	ready={!!newName.trim() && !nameProblem}
	onconfirm={create}
>
	<Input
		bind:value={newName}
		placeholder="glance"
		aria-label="Name"
		invalid={!!nameProblem}
		autocomplete="off"
		spellcheck="false"
	/>
	<p class="hint" class:wrong={nameProblem}>
		{#if nameProblem}<CodeText text={nameProblem} />{:else}&nbsp;{/if}
	</p>
</Confirm>

<Confirm
	bind:open={deleting}
	title={`Delete \`${file ? fileTitle(file.name) : ''}\`?`}
	text={file?.containers.length
		? `The file goes with the next rebuild, and with it ${file.containers.map((c) => `\`${c}\``).join(', ')}.`
		: 'The file goes with the next rebuild.'}
	action="Delete"
	onconfirm={() =>
		file &&
		change(file.name, { text: undefined, base: undefined, state: undefined, deleted: true })}
/>

<style>
	.problem {
		color: var(--color-crit);
		font-size: 0.875rem;
	}

	.none {
		color: var(--color-muted);
	}

	/* The list beside the file; on a narrow screen, a choice above it. */
	.body {
		display: grid;
		flex: 1 1 0;
		/* The list as wide as its longest name, up to a point. */
		grid-template-columns: fit-content(20rem) minmax(0, 1fr);
		gap: 1rem;
		min-height: 0;
	}

	:global(.file-list) {
		align-self: start;
		max-height: 100%;
		padding: 0.5rem;
		overflow-y: auto;
	}

	nav {
		display: grid;
		/* No wider than the list's column: a long name ends in an ellipsis. */
		grid-template-columns: minmax(0, 1fr);
		gap: 0.125rem;

		:global(.button) {
			min-width: 0;
			justify-content: start;
			gap: 0.5rem;
			transition-duration: 50ms;
		}
		:global(.current) {
			background: var(--color-muted-bg);
		}
	}

	.name {
		min-width: 0;

		&.deleted {
			color: var(--color-muted);
			text-decoration: line-through;
		}
	}

	.pick {
		display: none;
	}

	/* Above the files, apart from them, as wide as its label. */
	:global(.new-file) {
		margin-bottom: 0.5rem;
	}

	.hint {
		margin-top: 0.5rem;
		color: var(--color-muted);
		font-size: 0.8125rem;

		&.wrong {
			color: var(--color-crit);
		}
	}

	.file {
		display: flex;
		flex-direction: column;
		gap: 1rem;
		min-height: 0;
	}

	.controls {
		display: flex;
		/* When the buttons and the choice part, the choice goes on top. */
		flex-wrap: wrap-reverse;
		gap: 0.5rem;
	}

	.state {
		width: 9rem;
	}

	/* Takes what the window leaves, down to ten lines of the editor. */
	:global(.edit-file) {
		display: flex;
		flex: 0 1 auto;
		position: relative;
		flex-direction: column;
		min-height: calc(10 * 1.3rem + 1.5rem + 2px);
		overflow: hidden;
	}

	@media (width < 48rem) {
		.body {
			display: flex;
			flex-direction: column;
		}
		:global(.file-list) {
			display: none;
		}
		.pick {
			display: flex;
			gap: 0.5rem;

			.choose {
				flex: 1;
				min-width: 0;
			}
		}
	}
</style>
