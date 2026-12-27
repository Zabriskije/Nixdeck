<!-- The containers' folder: its files, each with its text and state, changed here and applied all
     together by one rebuild, which writes them first. -->
<script lang="ts">
	import { because } from '#lib/errors.ts';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		convertCompose,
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
	import { pendingText, type Pending } from '#lib/pending.ts';
	import FileDot from '#lib/components/FileDot.svelte';
	import Links from '#lib/components/Links.svelte';
	import InfoCard, { type Fact } from '#lib/components/InfoCard.svelte';
	import Input from '#lib/components/Input.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Select from '#lib/components/Select.svelte';
	import SideNav from '#lib/components/SideNav.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import StateMark from '#lib/components/StateMark.svelte';
	import Tools from '#lib/components/Tools.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { files, fileTitle, stacksPath } from '#lib/files.svelte.ts';
	import {
		WarnIcon,
		ContainerFileIcon,
		ConvertIcon,
		ContainerIcon,
		ContainerMultiIcon,
		DeleteIcon,
		NewFileIcon,
		RebuildIcon,
		StacksFolderIcon,
		UndoIcon
	} from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
	import { neededBy, ownStart, unmanaged, type CardNotice } from '#lib/reasons.ts';
	import Dialog from '#lib/components/Dialog.svelte';
	import CodeText from '#lib/components/CodeText.svelte';
	import { toasts } from '#lib/toasts.svelte.ts';
	import { convertible } from './compose.ts';
	import { loadDrafts, skeleton, storeDrafts, validName, type Draft } from './drafts.ts';
	import NixEditor from './NixEditor.svelte';
	import Rebuild from './Rebuild.svelte';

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
	const mark = (name: string): Pending | undefined =>
		!pending(name) ? undefined : deleted(name) ? 'deleted' : created(name) ? 'created' : 'changed';
	const deleted = (name: string) => !!drafts[name]?.deleted;
	let deleting = $state(false);

	/** Reads a file, and drops its text's draft if the file changed on disk since. */
	async function read(name: string) {
		const got = await readFolderFile(name);
		if (typeof got === 'string') {
			problem = got;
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

	let converting = $state(false);
	/** Replaces a file's Compose text with its Nix: undone as any edit. */
	async function convert(name: string) {
		if (converting) return;
		converting = true;
		const got = await convertCompose(text(name) ?? '', name);
		converting = false;
		if (typeof got === 'string') {
			toasts.say({
				key: 'convert',
				kind: 'error',
				icon: ConvertIcon,
				text: because('Could not convert', got)
			});
			return;
		}
		toasts.close('convert');
		setText(name, got.content);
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
	/** What the file's card says under its facts: what stops its change, or why its state is its own. */
	function fileNotice(f: FolderFile): CardNotice | undefined {
		const stop = blocker(f);
		if (stop) return { text: stop, tone: 'file' };
		if (f.ownStart) return { text: ownStart, tone: 'info' };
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
			if (!blocked) problem = started;
			return;
		}
		saved = { ...saved, ...changes.files };
		drafts = {};
		storeDrafts({});
		run = started;
		await files.refresh();
		if (selected && changes.delete.includes(selected))
			await goto(stacksPath(), { replaceState: true });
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
		if (!validName.test(name))
			return 'Start with a letter, then use only letters, digits, `-` and `_`.';
		if (list.some((f) => f.name === newFile)) return `\`${newFile}\` already exists.`;
	});

	function create() {
		const name = newName.trim();
		change(newFile, { created: true, text: skeleton(name) });
		goto(stacksPath(newFile));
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
		if (fresh) await goto(stacksPath(), { replaceState: true });
	}

	const pageFacts = $derived.by((): Fact[] => {
		const facts: Fact[] = [];
		if (files.folder)
			facts.push({ icon: StacksFolderIcon, value: files.folder.folder, label: 'Stacks folder' });
		if (run?.state === 'failed')
			facts.push({
				icon: WarnIcon,
				value: 'Last rebuild failed',
				label: outputClosed ? 'Show the output' : undefined,
				tone: 'warn',
				onclick: () => (outputClosed = false)
			});
		return facts;
	});

	const fileFacts = $derived.by((): Fact[] => {
		if (!file) return [];
		const facts: Fact[] = [{ icon: ContainerFileIcon, value: file.name, label: 'Nix file' }];
		// What runs it, once built: a group's target, or a container's service.
		if (file.built && file.group)
			facts.push({ icon: ContainerMultiIcon, value: `${file.group}.target`, label: 'Group' });
		else if (file.built && file.units.length === 1)
			facts.push({ icon: ContainerIcon, value: file.units[0], label: 'Service' });
		else {
			const names = file.containers;
			// One container named as the file is the title already.
			if (names.length > 1 || (names.length === 1 && names[0] !== fileTitle(file.name)))
				facts.push({
					icon: names.length > 1 ? ContainerMultiIcon : ContainerIcon,
					value: names.join(', '),
					label: names.length > 1 ? 'Containers' : 'Container'
				});
		}
		return facts;
	});
</script>

<!-- A file as the list and the choice on a narrow screen show it. -->
{#snippet fileLine(f: FolderFile)}
	<FileDot file={f} count={!f.group} />
	{const m = $derived(mark(f.name))}
	<Tooltip text={m && pendingText(m)}>
		<span class="ellipsis {m ? `pending-${m}` : ''}">{fileTitle(f.name)}</span>
	</Tooltip>{#if m}<span class="sr-only">{pendingText(m)}</span>{/if}
	{#if f.group}<GroupMark file={f} />{/if}
	<StateMark state={f.state} />
	{const notice = $derived(blocker(f))}
	{#if notice}
		<Notice tone="file" text={notice} />
	{/if}
{/snippet}

{#snippet fileChoice(name: string)}
	{const f = $derived(list.find((x) => x.name === name))}
	{#if f}{@render fileLine(f)}{/if}
{/snippet}

<svelte:head><title>Stack editor · {meta.name}</title></svelte:head>

<main class="page">
	<InfoCard title="Stack editor" facts={pageFacts} wrap>
		{#snippet end()}
			<Button
				variant="primary"
				disabled={!files.folder || busy || !!wrong || blocked || run?.state === 'running'}
				onclick={apply}
				label="Rebuild"
			>
				<RebuildIcon />
			</Button>
		{/snippet}
	</InfoCard>
	{#if problem}<p class="error-text"><CodeText text={problem} /></p>{/if}

	{#if !files.ready}
		<Spinner placeholder />
	{:else if !files.folder}
		<p class="description">
			<CodeText
				text="No stacks folder: set `user`, `flake` and the folder in the NixOS module to edit files here."
			/>
		</p>
	{:else}
		<SideNav
			label="Files"
			choice="File"
			items={list.map((f) => ({
				value: f.name,
				title: fileTitle(f.name),
				href: stacksPath(f.name)
			}))}
			current={selected ?? null}
			line={fileChoice}
		>
			{#snippet head()}
				<Button variant="outline" onclick={() => (naming = true)}>
					<NewFileIcon />
					<span>New file</span>
				</Button>
			{/snippet}
			{#snippet tools()}
				<Tooltip text="New file">
					<Button size="square" onclick={() => (naming = true)} aria-label="New file">
						<NewFileIcon />
					</Button>
				</Tooltip>
			{/snippet}

			{#if file}
				<div class="cards">
					<InfoCard
						title={fileTitle(file.name)}
						facts={fileFacts}
						notices={[fileNotice(file)]}
						level={2}
						wrap
						pending={mark(file.name)}
					>
						{#snippet lead()}<FileDot {file} count={!file.group} />{/snippet}
						{#snippet after()}{#if file.group}<GroupMark {file} />{/if}<StateMark
								state={file.state}
							/><Links units={file.units} group={file.group && `${file.group}.target`} />{/snippet}
						{#snippet end()}
							<Tools reverse>
								<Tooltip text="Discard the changes">
									<Button
										size="square"
										disabled={!pending(file.name)}
										onclick={() => (restoring = true)}
										aria-label="Discard the changes"
									>
										<UndoIcon />
									</Button>
								</Tooltip>
								<Tooltip text="Delete the file">
									<Button
										size="square"
										disabled={deleted(file.name) || created(file.name)}
										onclick={() => (deleting = true)}
										aria-label="Delete the file"
									>
										<DeleteIcon />
									</Button>
								</Tooltip>
								<span id="state-label" class="sr-only">State</span>
								<Select
									fit
									labelledby="state-label"
									value={chosen(file)}
									options={states(file)}
									disabled={deleted(file.name) ||
										created(file.name) ||
										(file.built && !!file.unmanaged)}
									onchange={(state) => setState(file, state)}
								/>
							</Tools>
						{/snippet}
					</InfoCard>
					<Card padding="none">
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
							{#if convertible(text(file.name)) && !deleted(file.name)}
								<Button
									class="card-corner"
									floating
									disabled={converting}
									onclick={() => convert(file.name)}
									label="Convert to Nix"
								>
									{#if converting}<Spinner />{:else}<ConvertIcon />{/if}
								</Button>
							{/if}
						{/if}
						<Rebuild bind:run bind:closed={outputClosed} />
					</Card>
				</div>
			{/if}
		</SideNav>
	{/if}
</main>

<Dialog
	bind:open={restoring}
	title={file && created(file.name)
		? `Discard \`${fileTitle(file.name)}\`?`
		: 'Discard the changes?'}
	text={file && created(file.name)
		? 'This file was not created yet, so its text will be lost.'
		: "The file's text and state will go back to the last rebuild."}
	action="Discard"
	onconfirm={() => file && discard(file.name)}
/>

<Dialog
	bind:open={naming}
	title="New file"
	text="The container gets the same name as the file. Both are created with the next rebuild."
	action="Create"
	ready={!!newName.trim() && !nameProblem}
	onconfirm={create}
>
	<div class="field">
		<Input
			bind:value={newName}
			placeholder="glance"
			aria-label="Name"
			invalid={!!nameProblem}
			autocomplete="off"
			spellcheck="false"
		/>
		<!-- Kept when empty, so the dialog does not grow as a problem shows. -->
		<p class="field-error">
			{#if nameProblem}<CodeText text={nameProblem} />{:else}&nbsp;{/if}
		</p>
	</div>
</Dialog>

<Dialog
	bind:open={deleting}
	title={`Delete \`${file ? fileTitle(file.name) : ''}\`?`}
	text={file?.containers.length
		? `The next rebuild deletes the file and ${file.containers.map((c) => `\`${c}\``).join(', ')}.`
		: 'The next rebuild deletes the file.'}
	action="Delete"
	onconfirm={() =>
		file &&
		change(file.name, { text: undefined, base: undefined, state: undefined, deleted: true })}
/>
