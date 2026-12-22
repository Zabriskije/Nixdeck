<!-- Signing in is up to the proxy in front: reached past it, or turned away by it, the app only
     says so. -->
<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import { SignInIcon } from '#lib/icons.ts';
	import { meta } from '#lib/meta.ts';
	import AuthPage from './AuthPage.svelte';

	function onsubmit(e: SubmitEvent) {
		e.preventDefault();
		location.reload();
	}
</script>

<AuthPage
	title="Sign in"
	lead="Not signed in: open {meta.name} through your proxy's address."
	{onsubmit}
>
	<Button variant="primary" type="submit" label="Try again"><SignInIcon /></Button>
</AuthPage>
