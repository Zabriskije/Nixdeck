<!-- The addresses the user gave a container, or a group and its containers. -->
<script lang="ts">
	import { LinkIcon } from '#lib/icons.ts';
	import { shownLinks } from '#lib/links.ts';
	import { shown } from '#lib/shown.svelte.ts';
	import Pills from './Pills.svelte';

	let {
		units,
		group
	}: {
		units: string[];
		/** The group's target, whose own link comes first. */
		group?: string;
	} = $props();

	const links = $derived(shownLinks(group ? [group, ...units] : units, shown.state.links));
</script>

<Pills
	pills={links.map((l) => ({ ...l, key: l.unit, tip: `Open ${new URL(l.href).host}` }))}
	icon={LinkIcon}
	more="More links"
	all="Links"
/>
