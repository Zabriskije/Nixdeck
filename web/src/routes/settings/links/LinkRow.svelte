<!-- A container's link, or a group's: its name, whose icon is part of the placeholder, and its address, each kept on Enter or on leaving the field. -->
<script lang="ts">
	import { setLink } from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import CodeText from '#lib/components/CodeText.svelte';
	import Input from '#lib/components/Input.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import { because, sentence } from '#lib/errors.ts';
	import { ContainerMultiIcon, DeleteIcon, LinkIcon } from '#lib/icons.ts';
	import { settings } from '#lib/settings.svelte.ts';
	import { shown } from '#lib/shown.svelte.ts';
	import { onMount, untrack } from 'svelte';

	let {
		unit,
		name,
		group,
		fresh,
		onclear,
		onremove
	}: {
		unit: string;
		name: string;
		/** It is a group: a container may have its name too. */
		group: boolean;
		/** Just added: its address is what to write first. */
		fresh: boolean;
		/** Its address is emptied: the row stays, with no link. */
		onclear: () => void;
		onremove: () => void;
	} = $props();

	const whose = $derived(group ? `${name} (group)` : name);
	const kept = $derived(shown.state.links[unit]);
	const keptText = $derived(kept?.text ?? '');
	const keptUrl = $derived(kept?.url ?? '');
	// What the fields show: what is kept, or what is being typed.
	let text = $derived(keptText);
	let url = $derived(keptUrl);

	let wrong = $state<{ field?: string; error: string } | null>(null);
	let address = $state<HTMLInputElement>();
	onMount(() => {
		if (untrack(() => fresh)) address?.focus();
	});

	// One at a time, so the last typed is the last kept.
	let last: Promise<unknown> = Promise.resolve();
	function send(link: { url: string; text: string } | null) {
		last = last.then(async () => {
			const { refusal, ...done } = await setLink(unit, link);
			wrong = refusal ?? null;
			if (refusal || !('answer' in done) || !done.answer) return;
			shown.state = done.answer;
			// As the server wrote it, unless more was typed meanwhile.
			const now = done.answer.links[unit];
			if (link && url.trim() === link.url) url = now?.url ?? '';
			if (link && text.trim() === link.text) text = now?.text ?? '';
		});
		return last;
	}

	function save() {
		const link = { url: url.trim(), text: text.trim() };
		if (link.url === keptUrl && link.text === keptText) wrong = null;
		else if (link.url) send(link);
		else if (kept) {
			onclear();
			send(null);
		} else wrong = null;
	}

	async function remove() {
		if (kept) await send(null);
		if (!wrong || !kept) onremove();
	}

	/** Enter keeps what is typed, as leaving the field does. */
	function onkeydown(e: KeyboardEvent & { currentTarget: HTMLInputElement }) {
		if (e.key === 'Enter' && !e.isComposing) e.currentTarget.blur();
	}
</script>

<div class="link-row">
	<span class="name">
		<span class="ellipsis" title={name}>{name}</span>
		{#if group}<Tooltip text="Group"><ContainerMultiIcon /></Tooltip>{/if}
	</span>
	<div class="text">
		<Input
			aria-label="Link name for {whose}"
			icon={text ? undefined : LinkIcon}
			placeholder="Name (optional)"
			maxlength={24}
			autocomplete="off"
			disabled={settings.locked}
			invalid={wrong?.field === 'text'}
			bind:value={text}
			onchange={save}
			{onkeydown}
		/>
	</div>
	<div class="url">
		<Input
			aria-label="Address for {whose}"
			placeholder="https://example.com"
			type="text"
			inputmode="url"
			autocomplete="off"
			autocapitalize="off"
			spellcheck={false}
			disabled={settings.locked}
			invalid={wrong?.field === 'url'}
			bind:value={url}
			bind:ref={address}
			onchange={save}
			{onkeydown}
		/>
	</div>
	<div class="remove">
		<Tooltip text="Delete">
			<Button
				size="square"
				aria-label="Delete the link of {whose}"
				disabled={settings.locked}
				onclick={remove}
			>
				<DeleteIcon />
			</Button>
		</Tooltip>
	</div>
	{#if wrong}
		<p class="field-error">
			<CodeText
				text={wrong.field ? sentence(wrong.error) : because('Could not save it', wrong.error)}
			/>
		</p>
	{/if}
</div>

<style>
	.link-row {
		display: grid;
		grid-column: 1 / -1;
		grid-template-columns: subgrid;
		align-items: center;
		row-gap: var(--space-1);
	}

	.name {
		display: flex;
		align-items: center;
		gap: var(--mark-gap);
		min-width: 0;
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		font-weight: 500;

		:global(.icon) {
			color: var(--color-muted);
			font-size: var(--icon-size);
		}
	}

	.field-error {
		grid-column: 2 / -1;
	}

	@container links (width < 36rem) {
		.link-row {
			row-gap: var(--space-2);
		}
		.remove {
			grid-area: 1 / 2;
		}
		.text,
		.url,
		.field-error {
			grid-column: 1 / -1;
		}
	}
</style>
