<script lang="ts">
	import Button from '#lib/components/Button.svelte';
	import { meta } from '#lib/meta.ts';
	import Section from '../Section.svelte';
	import licenses from './licenses.txt?url';
</script>

<Section title={meta.name}>
	{#snippet description()}
		<p>Version {meta.version}</p>
		<p>
			<a href={meta.source} target="_blank" rel="noreferrer">Source code</a>, under the
			<a href="{meta.source}/blob/main/LICENSE.md" target="_blank" rel="noreferrer">
				AGPL-3.0 license
			</a>.
		</p>
	{/snippet}
	<div><Button href={licenses} newTab label="Open source licenses" /></div>
</Section>
