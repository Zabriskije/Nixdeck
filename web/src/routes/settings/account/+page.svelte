<script lang="ts">
	import CodeText from '#lib/components/CodeText.svelte';
	import { because } from '#lib/errors.ts';
	import {
		endSession,
		sessions,
		sessionTimeout,
		setSessionTimeout,
		type SessionView,
		type Timeout
	} from '#lib/api.ts';
	import Button from '#lib/components/Button.svelte';
	import Input from '#lib/components/Input.svelte';
	import Locked from '#lib/components/Locked.svelte';
	import NewPassword, { newPasswordReady } from '#lib/components/NewPassword.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Table from '#lib/components/Table.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import Select from '#lib/components/Select.svelte';
	import { duration } from '#lib/format.ts';
	import { LockIcon, SignOutIcon } from '#lib/icons.ts';
	import { now } from '#lib/now.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { managedNote, settings } from '#lib/settings.svelte.ts';
	import Section from '../Section.svelte';
	import Setting from '../Setting.svelte';

	let list = $state<SessionView[] | null>(null);
	let failed = $state<string | null>(null);

	async function load() {
		list = await sessions();
	}
	let timeout = $state<Timeout | null>(null);
	let timeoutError = $state<string | null>(null);

	const timeouts: [Timeout, string][] = [
		['access', 'At every access'],
		['1h', 'After 1 hour of inactivity'],
		['6h', 'After 6 hours of inactivity'],
		['12h', 'After 12 hours of inactivity'],
		['1d', 'After 1 day of inactivity'],
		['1w', 'After 1 week of inactivity'],
		['30d', 'After 1 month of inactivity']
	];

	async function saveTimeout() {
		if (!timeout) return;
		timeoutError = await setSessionTimeout(timeout);
		if (timeoutError) timeout = await sessionTimeout();
		load();
	}

	if (session.password) load();
	// Again when the settings' file changes.
	$effect(() => {
		void settings.version;
		if (session.password) sessionTimeout().then((t) => (timeout = t));
	});

	let current = $state('');
	let password = $state('');
	let again = $state('');
	let changing = $state(false);
	let changeError = $state<string | null>(null);
	let changed = $state(false);

	async function change(e: SubmitEvent) {
		e.preventDefault();
		changing = true;
		changeError = await session.changePassword(current, password);
		changing = false;
		if (changeError) return;
		changed = true;
		current = password = again = '';
		load();
	}

	async function end(s: SessionView) {
		if (s.current) return session.signOut();
		failed = await endSession(s.id);
		load();
	}

	const day = (iso: string) =>
		new Date(iso).toLocaleDateString('en', {
			day: 'numeric',
			month: 'short',
			year: 'numeric'
		});

	/** A browser with a page open was last seen now. */
	function seen(s: SessionView) {
		const seconds = (now.current - Date.parse(s.lastSeen)) / 1000;
		return s.current || seconds < 60 ? 'Now' : `${duration(seconds)} ago`;
	}
</script>

{#snippet noSessions()}{#if list}No browsers signed in.{:else}<Spinner />{/if}{/snippet}

{#if session.auth === 'none'}
	<p class="description">Authentication is disabled in the NixOS configuration.</p>
{:else if session.auth === 'proxy'}
	<Section title="Account">
		{#snippet actions()}
			{#if session.logout}
				<Button onclick={() => session.signOut()} label="Sign out"><SignOutIcon /></Button>
			{/if}
		{/snippet}
		{#snippet description()}
			<p>Signed in as <code>{session.user}</code> via proxy.</p>
			<p>Sessions and password are managed there.</p>
		{/snippet}
	</Section>
{:else}
	<Section title="Active sessions">
		{#snippet actions()}
			<Button onclick={() => session.signOut()} label="Sign out"><SignOutIcon /></Button>
		{/snippet}
		{#snippet description()}<p>Browsers currently signed in.</p>{/snippet}

		{#if failed}<p class="error-text">
				<CodeText text={because('Could not sign it out', failed)} />
			</p>{/if}

		<Table class="sessions" empty={list?.length ? undefined : noSessions}>
			<thead>
				<tr>
					<th>Browser</th>
					<th>IP address</th>
					<th>Signed in</th>
					<th>Last seen</th>
					<th><span class="sr-only">Actions</span></th>
				</tr>
			</thead>
			<tbody>
				{#each list ?? [] as s (s.id)}
					<tr>
						<td>
							<span class="name">
								{s.browser}{#if s.current}<span class="pill pill-text">This browser</span>{/if}
							</span>
						</td>
						<td>{s.ip}</td>
						<td>{day(s.created)}</td>
						<td>{seen(s)}</td>
						<td class="actions">
							<Tooltip text="Sign out">
								<Button
									variant="ghost"
									size="small-square"
									aria-label="Sign out {s.browser}"
									onclick={() => end(s)}
								>
									<SignOutIcon />
								</Button>
							</Tooltip>
						</td>
					</tr>
				{/each}
			</tbody>
		</Table>
	</Section>

	<hr />

	<Section title="Password">
		{#snippet description()}
			{#if session.auth === 'declared'}
				<Locked text={'The password is set in `services.nixdeck.' + session.option + '`.'} />
				<p>
					To change it, run <code>nixdeck hash-password</code> and update
					{session.option === 'passwordHashFile' ? 'that file' : 'the configuration'}.
				</p>
			{:else}
				<p>Changing it signs out all other browsers.</p>
			{/if}
		{/snippet}

		{#if session.auth !== 'declared'}
			<form class="form form-column" novalidate onsubmit={change}>
				<div class="field">
					<label class="sr-only" for="current-password">Current password</label>
					<Input
						id="current-password"
						type="password"
						icon={LockIcon}
						placeholder="Current password"
						autocomplete="current-password"
						required
						invalid={!!changeError}
						bind:value={current}
						oninput={() => ((changeError = null), (changed = false))}
					/>
					{#if changeError}<p class="field-error"><CodeText text={changeError} /></p>{/if}
				</div>
				<NewPassword bind:value={password} bind:again />
				<div class="form-submit">
					<Button
						type="submit"
						disabled={changing || current === '' || !newPasswordReady(password, again)}
						label="Change password"
					>
						{#if changing}<Spinner />{/if}
					</Button>
					{#if changed}<span class="description">Password changed.</span>{/if}
				</div>
			</form>
		{/if}

		<!-- Drawn once it is known, so it does not show empty first. -->
		{#if timeout}
			<Setting label="Require password" error={timeoutError}>
				{#snippet note()}{#if settings.managed}<Locked {...managedNote} />{/if}{/snippet}
				{#snippet children(id)}
					<Select
						{id}
						fit
						bind:value={timeout}
						options={timeouts}
						disabled={settings.locked}
						onchange={saveTimeout}
					/>
				{/snippet}
			</Setting>
		{/if}
	</Section>
{/if}
