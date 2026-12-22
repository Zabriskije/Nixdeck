<!-- Adds a channel, or changes one: its service, its name (the service's, until written) and the
     service's fields, with a test before it is kept. -->
<script lang="ts">
	import { because } from '#lib/errors.ts';
	import {
		saveChannel,
		testChannel,
		type AlertChannel,
		type AlertService,
		type Refusal
	} from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import CodeText from '#lib/components/CodeText.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Input from '#lib/components/Input.svelte';
	import Select from '#lib/components/Select.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import { DoneIcon, LockIcon, TestIcon } from '#lib/icons.ts';
	import { defaultName } from './names.ts';

	let {
		open = $bindable(),
		services,
		channel,
		names,
		onsaved
	}: {
		open: boolean;
		services: AlertService[];
		/** The channel it changes; null to add one. */
		channel: AlertChannel | null;
		/** The other channels' names. */
		names: string[];
		onsaved: () => void;
	} = $props();

	const id = $props.id();
	// From the channel it changes, until the form changes them. It mounts anew each time it opens.
	let serviceID = $derived<string | null>(channel?.service ?? services[0]?.id ?? null);
	let typedName = $derived<string | null>(channel?.name ?? null);
	let fields = $derived<Record<string, string>>({ ...channel?.fields });
	let problem = $state<Refusal | null>(null);
	// What the problem stopped: sending the test, or keeping the channel.
	let stopped = $state('');
	let testing = $state(false);
	let tested = $state(false);

	const service = $derived(services.find((s) => s.id === serviceID));
	const name = $derived(typedName ?? (service ? defaultName(service, fields, names) : ''));
	/** A secret the channel keeps, which an empty field leaves as it is. */
	const kept = (key: string) => channel?.service === serviceID && !!channel?.secrets?.includes(key);
	/** One of them that comes from a file of the user's, which the app does not change. */
	const locked = (key: string) => kept(key) && !!channel?.locked?.includes(key);
	const ready = $derived(
		!!service &&
			name.trim() !== '' &&
			service.fields.every((f) => f.optional || fields[f.key]?.trim() || (f.secret && kept(f.key)))
	);
	const draft = $derived({ id: channel?.id, name, service: serviceID ?? '', fields });

	function changed() {
		problem = null;
		tested = false;
	}

	async function test() {
		testing = true;
		stopped = 'Not sent';
		problem = await testChannel(draft);
		tested = !problem;
		testing = false;
	}

	async function save(): Promise<boolean> {
		stopped = 'Could not save it';
		problem = await saveChannel(draft);
		if (problem) return false;
		onsaved();
		return true;
	}

	const errorOf = (key: string) => (problem?.field === key ? problem.error : null);
</script>

<Dialog
	bind:open
	title={channel ? `Edit \`${channel.name}\`` : 'Add channel'}
	action={channel ? 'Save' : 'Add'}
	{ready}
	submit={save}
>
	<div class="field">
		<label id="service-{id}" for="service-button-{id}">Service</label>
		<Select
			id="service-button-{id}"
			labelledby="service-{id}"
			bind:value={serviceID}
			options={services.map((s) => [s.id, s.label])}
			onchange={changed}
		/>
	</div>

	{#if service?.note || service?.docs}
		<p class="description note">
			{#if service.note}<CodeText text={service.note} />{/if}
			{#if service.docs}<a href={service.docs} target="_blank" rel="noreferrer">Setup guide</a>{/if}
		</p>
	{/if}

	<div class="field">
		<label for="name-{id}">Name</label>
		<Input
			id="name-{id}"
			value={name}
			autocomplete="off"
			invalid={!!errorOf('name')}
			oninput={(e) => ((typedName = e.currentTarget.value), changed())}
		/>
		{#if errorOf('name')}<p class="field-error"><CodeText text={errorOf('name') ?? ''} /></p>{/if}
	</div>

	{#each service?.fields ?? [] as f (`${serviceID}-${f.key}`)}
		<div class="field">
			<label for="{f.key}-{id}">
				{f.label}{#if f.optional}<span class="optional">Optional</span>{/if}
			</label>
			{#if locked(f.key)}
				<Input id="{f.key}-{id}" icon={LockIcon} value="Set in settings.yaml" disabled />
			{:else}
				<Input
					id="{f.key}-{id}"
					type={f.secret ? 'password' : 'text'}
					placeholder={f.secret && kept(f.key) ? 'Unchanged' : f.placeholder}
					autocomplete="off"
					spellcheck="false"
					invalid={!!errorOf(f.key)}
					value={fields[f.key] ?? ''}
					oninput={(e) => ((fields = { ...fields, [f.key]: e.currentTarget.value }), changed())}
				/>
			{/if}
			{#if errorOf(f.key)}
				<p class="field-error"><CodeText text={errorOf(f.key) ?? ''} /></p>
			{:else if f.hint}
				<p class="field-hint"><CodeText text={f.hint} /></p>
			{/if}
		</div>
	{/each}

	{#if problem && !problem.field}<p class="error-text">
			<CodeText text={because(stopped, problem.error)} />
		</p>{/if}
	{#if tested}<p class="description">Sent: check that it arrived.</p>{/if}

	{#snippet extra()}
		<Button onclick={test} disabled={!ready || testing} label="Test">
			{#if testing}<Spinner />{:else if tested}<DoneIcon />{:else}<TestIcon />{/if}
		</Button>
	{/snippet}
</Dialog>

<style>
	label {
		display: flex;
		justify-content: space-between;
		font-size: var(--text-sm);
		line-height: var(--leading-sm);
		font-weight: 500;
	}

	.optional {
		color: var(--color-muted);
		font-weight: 400;
	}

	.note {
		/* On a line of its own, under the note. */
		a {
			display: block;
			width: fit-content;
		}
	}
</style>
