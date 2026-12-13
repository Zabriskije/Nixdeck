<script lang="ts">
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
	import NewPassword, { newPasswordReady } from '#lib/components/NewPassword.svelte';
	import Spinner from '#lib/components/Spinner.svelte';
	import Table from '#lib/components/Table.svelte';
	import Tooltip from '#lib/components/Tooltip.svelte';
	import Select from '#lib/components/Select.svelte';
	import { duration } from '#lib/format.ts';
	import { LockIcon, SignOutIcon } from '#lib/icons.ts';
	import { now } from '#lib/now.svelte.ts';
	import { session } from '#lib/session.svelte.ts';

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
		['1m', 'After 1 month of inactivity']
	];

	async function saveTimeout() {
		if (!timeout) return;
		timeoutError = await setSessionTimeout(timeout);
		load();
	}

	if (session.auth !== 'none') {
		load();
		sessionTimeout().then((t) => (timeout = t));
	}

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

<h3>Account</h3>
<p>Password and signed-in browsers.</p>
<hr />

{#if session.auth === 'none'}
	<p>Authentication is disabled in the NixOS configuration.</p>
{:else}
	<h4>Password</h4>
	{#if session.auth === 'declared'}
		<p>The password is managed in the NixOS configuration.</p>
		<p class="small">
			To change it, run <code>sysdeck hash-password</code> and update the configuration.
		</p>
	{:else}
		<p>Changing it signs out all other browsers.</p>
		<form class="change" novalidate onsubmit={change}>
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
				{#if changeError}<p class="field-error">{changeError}</p>{/if}
			</div>
			<NewPassword bind:value={password} bind:again />
			<div class="submit">
				<Button
					type="submit"
					disabled={changing || current === '' || !newPasswordReady(password, again)}
				>
					{#if changing}<Spinner />{/if}
					Change password
				</Button>
				{#if changed}<span class="small">Password changed.</span>{/if}
			</div>
		</form>
	{/if}
	<hr />

	<div class="head">
		<div>
			<h4>Sessions</h4>
			<p>Browsers where you are signed in.</p>
		</div>
		<Button onclick={() => session.signOut()}><SignOutIcon />Sign out</Button>
	</div>

	<div class="timeout">
		<span id="timeout-label" class="label">Require password</span>
		<Select
			labelledby="timeout-label"
			bind:value={timeout}
			options={timeouts}
			disabled={!timeout}
			onchange={saveTimeout}
		/>
	</div>
	{#if timeoutError}<p class="error">Could not save it: {timeoutError}.</p>{/if}

	{#if failed}<p class="error">Could not sign it out: {failed}.</p>{/if}

	<Table class="sessions">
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
					<td class="browser">
						{s.browser}
						{#if s.current}<span class="badge">This browser</span>{/if}
					</td>
					<td class="tabular">{s.ip}</td>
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
			{:else}
				<tr>
					<td colspan="5" class="empty">
						{#if list}No browsers signed in.{:else}<Spinner />{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</Table>
{/if}

<style>
	h3 {
		margin-bottom: 0.5rem;
		font-size: 1.25rem;
		font-weight: 500;
	}

	h4 {
		margin: 0 0 0.25rem;
		font-size: 1.125rem;
		font-weight: 500;
	}

	p {
		color: var(--color-muted);
		font-size: 0.875rem;
		line-height: 1.625;
	}

	hr {
		margin: 1rem 0;
	}

	.small {
		font-size: 0.75rem;
	}

	.change {
		display: grid;
		gap: 0.625rem;
		max-width: 21.5em;
		margin-top: 1rem;

		:global(.icon) {
			font-size: 1rem;
		}
	}

	.submit {
		display: flex;
		align-items: center;
		gap: 1rem;

		:global(.button) {
			gap: 0.5rem;
		}
	}

	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 1rem;

		:global(.button) {
			gap: 0.5rem;
		}
		:global(.icon) {
			font-size: 1rem;
		}
	}

	.timeout {
		display: grid;
		gap: 0.5rem;
		max-width: 21.5em;
		margin-bottom: 1rem;

		.label {
			font-size: 0.875rem;
			font-weight: 500;
		}
	}

	.error {
		margin-bottom: 1rem;
		color: var(--color-crit);
	}

	th,
	td {
		padding: 0 1rem;

		&:first-child {
			padding-inline-start: 1.25rem;
		}
	}

	td {
		height: 3.25rem;
		white-space: nowrap;
	}

	.browser {
		font-weight: 500;
	}

	.badge {
		margin-inline-start: 0.5rem;
		padding: 0.125rem 0.5rem;
		border: 1px solid var(--color-border);
		border-radius: 999px;
		color: var(--color-muted);
		font-size: 0.75rem;
		font-weight: 500;
	}

	.actions {
		width: 1%;
		padding-inline-end: 0.75rem;
		text-align: end;

		:global(.icon) {
			font-size: 1.1em;
		}
	}

	.empty {
		height: 6rem;
		color: var(--color-muted);
		text-align: center;
	}
</style>
