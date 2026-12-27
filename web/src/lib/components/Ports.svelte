<!-- The ports a container, or a group's containers, publish on the machine: each opens its address. -->
<script lang="ts">
	import { PortsIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { shownPorts } from '#lib/ports.ts';
	import Pills from './Pills.svelte';

	let {
		units,
		text = false
	}: {
		units: string[];
		/** Links in a line of text, not pills. */
		text?: boolean;
	} = $props();

	const ports = $derived(
		shownPorts(
			units.map((u) => live.stats?.ports?.[u]),
			location.hostname
		)
	);
</script>

<Pills
	pills={ports.map((p) => ({ ...p, key: p.port, tip: `Open port ${p.port}` }))}
	icon={PortsIcon}
	more="More ports"
	{text}
/>
