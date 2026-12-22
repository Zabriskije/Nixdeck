<script lang="ts">
	let {
		state,
		hollow = false
	}: {
		state: 'good' | 'warn' | 'crit' | 'idle';
		/** A ring: for what the system does not have at all. */
		hollow?: boolean;
	} = $props();
</script>

<span class={['dot', { hollow }]} style:--dot="var(--color-{state})"></span>

<style>
	.dot {
		flex-shrink: 0;
		width: var(--mark-dot);
		height: var(--mark-dot);
		border-radius: var(--radius-full);
		background: var(--dot);

		&.hollow {
			border: 1.5px solid var(--dot);
			background: none;
		}
	}
</style>
