<!-- A container's state as a dot, named in its tooltip. -->
<script lang="ts">
	import type { Unit } from '#lib/api.ts';
	import { stateName, unitState } from '#lib/units.ts';
	import StatusDot from './StatusDot.svelte';
	import Tooltip from './Tooltip.svelte';

	let { unit, size }: { unit: Unit; size?: string } = $props();
</script>

<Tooltip text={stateName(unit)}>
	<span class="dot"><StatusDot state={unitState(unit)} {size} /></span>
</Tooltip>

<style>
	.dot {
		display: inline-flex;
	}
</style>
