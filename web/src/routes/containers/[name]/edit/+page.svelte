<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { readFile, startRebuild, writeFile, type Problem, type Run } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Card from '#lib/components/Card.svelte';
	import InfoCard from '#lib/components/InfoCard.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import UnitDot from '#lib/components/UnitDot.svelte';
	import { FileIcon, UndoIcon } from '#lib/icons.ts';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { meta } from '#lib/meta.ts';
	import { detailPath, displayName, unitAt } from '#lib/units.ts';
	import Confirm from './Confirm.svelte';
	import NixEditor from './NixEditor.svelte';
	import Rebuild from './Rebuild.svelte';

	$effect(() => {
		live.connect();
		return () => live.disconnect();
	});

	const unit = $derived(unitAt(page.params.name ?? '', live.units.values()));
	const title = $derived(unit ? displayName(unit) : (page.params.name ?? ''));

	let path = $state('');
	let saved = $state<string | null>(null);
	let text = $state('');
	let problem = $state<string | null>(null);
	let busy = $state(false);
	/** The rebuild this page follows. */
	let run = $state<Run | null>(null);
	/** What is wrong in the text, if the check found anything. */
	let wrong = $state<Problem | null>(null);

	const changed = $derived(saved !== null && text !== saved);
	/** Saved from this page since it opened, and not changed since. */
	let stored = $state(false);
	let restoring = $state(false);

	// The file is read once the container is known, and again only for another one.
	let loaded = '';
	$effect(() => {
		const name = unit?.name;
		if (!name || name === loaded) return;
		loaded = name;
		readFile(name).then((file) => {
			if (typeof file === 'string') {
				problem = file;
				return;
			}
			path = file.path;
			saved = file.content;
			text = draftOf(name, file.content) ?? file.content;
		});
	});

	async function save(): Promise<boolean> {
		if (!unit || busy) return false;
		if (!changed) return true;
		busy = true;
		problem = await writeFile(unit.name, text);
		if (!problem) {
			saved = text;
			stored = true;
		}
		busy = false;
		return !problem;
	}

	async function apply() {
		if (!(await save())) return;
		busy = true;
		const started = await startRebuild();
		busy = false;
		if (typeof started === 'string') problem = `Could not start the rebuild: ${started}`;
		else run = started;
	}

	// Changes not saved stay as a draft, found again when the page opens within five minutes of
	// leaving it, and only on the file it started from: one changed since opens as it is now.
	type Draft = { text: string; base: string; left?: number };
	const keep = 5 * 60 * 1000;
	const draftKey = (name: string) => `draft:${name}`;

	function draftOf(name: string, content: string): string | undefined {
		const raw = localStorage.getItem(draftKey(name));
		if (!raw) return;
		const draft: Draft = JSON.parse(raw);
		if (draft.base === content && (draft.left === undefined || Date.now() - draft.left < keep))
			return draft.text;
		localStorage.removeItem(draftKey(name));
	}

	$effect(() => {
		if (!unit || saved === null) return;
		if (changed) {
			const draft: Draft = { text, base: saved };
			localStorage.setItem(draftKey(unit.name), JSON.stringify(draft));
		} else localStorage.removeItem(draftKey(unit.name));
	});

	/** Starts the draft's five minutes. */
	function stamp() {
		if (!unit || !changed) return;
		const draft: Draft = { text, base: saved ?? '', left: Date.now() };
		localStorage.setItem(draftKey(unit.name), JSON.stringify(draft));
	}
	beforeNavigate(stamp);

	$effect(() => {
		if (changed) stored = false;
	});

	const fileFact = $derived({
		icon: FileIcon,
		value: path,
		label: changed ? 'Draft' : stored ? 'Saved' : undefined,
		tone: changed ? ('warn' as const) : stored ? ('good' as const) : undefined
	});
</script>

<svelte:window onpagehide={stamp} />

<svelte:head><title>Edit {title} · {meta.name}</title></svelte:head>

<main class="page fit">
	<InfoCard
		{title}
		href={unit && detailPath(unit, live.units.values())}
		facts={path ? [fileFact] : []}
		wrap
	>
		{#snippet lead()}{#if unit}<UnitDot {unit} size="0.625rem" />{/if}{/snippet}
		{#snippet end()}
			<div class="buttons">
				<Tooltip text="Restore">
					<Button
						size="square"
						disabled={!changed || busy}
						onclick={() => (restoring = true)}
						aria-label="Restore"><UndoIcon /></Button
					>
				</Tooltip>
				<Button variant="outline" disabled={!changed || busy} onclick={save} label="Save" />
				<Button
					variant="primary"
					disabled={saved === null || busy || !!wrong || run?.state === 'running'}
					onclick={apply}
					label="Save and rebuild"
				/>
			</div>
		{/snippet}
	</InfoCard>
	{#if problem}<p class="problem">{problem}</p>{/if}
	<Card class="edit-file">
		{#if saved === null}
			{#if !problem}<span class="loading"><Spinner /></span>{/if}
		{:else}
			<NixEditor bind:value={text} bind:problem={wrong} onsave={save} />
		{/if}
		<Rebuild bind:run />
	</Card>
</main>

<Confirm
	bind:open={restoring}
	title="Restore the file?"
	text="Your changes since the last save will be lost."
	action="Restore"
	onconfirm={() => saved !== null && (text = saved)}
/>

<style>
	/* One line while it fits; then the main one above. */
	.buttons {
		display: flex;
		flex-wrap: wrap-reverse;
		gap: 0.5rem;
	}

	.problem {
		color: var(--color-crit);
		font-size: 0.875rem;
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

	.loading {
		align-self: center;
		padding: 3rem 0;
		color: var(--color-muted);
	}
</style>
