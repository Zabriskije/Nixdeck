<!-- A new password, typed twice. The form sends it only when `again` matches `value`. -->
<script lang="ts">
	import { LockIcon } from '#lib/icons.ts';
	import Input from './Input.svelte';

	/** As the server asks (auth.MinLength). */
	const MIN_LENGTH = 8;

	type Props = { value: string; again: string; autofocus?: boolean };
	let { value = $bindable(''), again = $bindable(''), autofocus = false }: Props = $props();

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
		bind:value
	/>
</div>
<div class="field">
	<label class="sr-only" for="new-password-again">Confirm password</label>
	<Input
		id="new-password-again"
		type="password"
		icon={LockIcon}
		placeholder="Confirm password"
		autocomplete="new-password"
		minlength={MIN_LENGTH}
		required
		invalid={differ}
		bind:value={again}
	/>
	{#if differ}<p class="field-error">The two passwords differ.</p>{/if}
</div>
