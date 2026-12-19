<!-- A container's state as a dot, with its health check's, named in its tooltip. -->
<script lang="ts">
	import type { Unit } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { stateName, unitState } from '#lib/units.ts';
	import StatusDot from './StatusDot.svelte';
	import Tooltip from './Tooltip.svelte';

	let { unit, size }: { unit: Unit; size?: string } = $props();

	const health = $derived(live.stats?.health?.[unit.name]);
</script>

<Tooltip text={stateName(unit, health)}>
	<span class="dot"><StatusDot state={unitState(unit, health)} {size} /></span>
</Tooltip>

<style>
	.dot {
		display: inline-flex;
	}
</style>
