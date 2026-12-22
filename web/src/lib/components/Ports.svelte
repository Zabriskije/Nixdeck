<!-- The ports a container, or a group's containers, publish on the machine: each opens its address
     in a new tab. Pills, past two the first and the rest in a menu; or links in a line of text. -->
<script lang="ts">
	import { PortsIcon } from '#lib/icons.ts';
	import { live } from '#lib/live.svelte.ts';
	import { shownPorts, type ShownPort } from '#lib/ports.ts';
	import Menu from './Menu.svelte';
	import MenuItem from './MenuItem.svelte';
	import Tooltip from './Tooltip.svelte';

	let { units, text = false }: { units: string[]; text?: boolean } = $props();

	const ports = $derived(
		shownPorts(
			units.map((u) => live.stats?.ports?.[u]),
			location.hostname
		)
	);
	// Past two pills, the first and the rest in a menu; a line of text has them all.
	const folded = $derived(!text && ports.length > 2);
	const shown = $derived(folded ? ports.slice(0, 1) : ports);
	const rest = $derived(folded ? ports.slice(1) : []);
</script>

<!-- No space around: a line of text puts its own. -->
{#snippet port(p: ShownPort)}{#if p.href}<Tooltip text="Open port {p.port}">
			<a
				class={text ? 'text-action' : 'pill pill-text pill-action'}
				href={p.href}
				target="_blank"
				rel="noopener noreferrer"
			>
				{p.label}
			</a>
		</Tooltip>{:else}<span class={text ? undefined : 'pill pill-text'}>
			{p.label}
		</span>{/if}{/snippet}

{#if ports.length}
	<span class={['ports', { text }]}>
		{#each shown as p, i (p.port)}{text && i ? ', ' : ''}{@render port(p)}{/each}
		{#if rest.length}
			<Menu pill label="More ports" tip="More ports">
				{#snippet trigger()}+{rest.length}{/snippet}
				{#each rest as p (p.port)}
					<MenuItem icon={PortsIcon} href={p.href} external disabled={!p.href}>{p.label}</MenuItem>
				{/each}
			</Menu>
		{/if}
	</span>
{/if}

<style>
	.ports {
		display: inline-flex;
		flex-shrink: 0;
		align-items: center;
		gap: var(--space-1);
		font-family: var(--font-sans);

		/* A line of text: its commas and spaces are its gaps. */
		&.text {
			display: inline;
		}
	}
</style>
