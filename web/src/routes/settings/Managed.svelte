<!-- Says that the settings here are the NixOS configuration's; nothing when they are the app's. -->
<script lang="ts">
	import { settings } from '#lib/settings.svelte.ts';
	import Locked from './Locked.svelte';
</script>

{#if settings.managed}
	<Locked
		text="Managed in `services.sysdeck.settings`"
		more="While it is set, `settings.yaml` is ignored."
	/>
{/if}
