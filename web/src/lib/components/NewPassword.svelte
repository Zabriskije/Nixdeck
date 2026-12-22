<!-- A new password, typed twice. The form sends it only when newPasswordReady says so. -->
<script lang="ts" module>
	/** As the server asks (auth.MinLength), in characters as Go counts them. */
	const MIN_LENGTH = 8;

	const short = (value: string) => [...value].length < MIN_LENGTH;

	/** The new password is long enough and typed the same twice. */
	export function newPasswordReady(value: string, again: string) {
		return !short(value) && value === again;
	}
</script>

<script lang="ts">
	import { LockIcon } from '#lib/icons.ts';
	import Input from './Input.svelte';

	type Props = { value: string; again: string; autofocus?: boolean };
	let { value = $bindable(''), again = $bindable(''), autofocus = false }: Props = $props();

	/** The first field was left: from then on, a short password says so. */
	let left = $state(false);
	const tooShort = $derived(left && value !== '' && short(value));
	const differ = $derived(again !== '' && again !== value);
</script>

<div class="field">
	<label class="sr-only" for="new-password">New password</label>
	<Input
		id="new-password"
		type="password"
		icon={LockIcon}
		placeholder="New password"
		autocomplete="new-password"
		minlength={MIN_LENGTH}
		required
		{autofocus}
		invalid={tooShort}
		bind:value
		onblur={() => (left = true)}
	/>
	{#if tooShort}<p class="field-error">Use at least {MIN_LENGTH} characters.</p>{/if}
</div>
<div class="field">
	<label class="sr-only" for="new-password-again">Confirm password</label>
	<Input
		id="new-password-again"
		type="password"
		icon={LockIcon}
		placeholder="Confirm password"
		autocomplete="new-password"
		required
		invalid={differ}
		bind:value={again}
	/>
	{#if differ}<p class="field-error">The two passwords do not match.</p>{/if}
</div>
