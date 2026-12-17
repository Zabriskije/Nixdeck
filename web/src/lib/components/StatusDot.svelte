<script lang="ts">
	let {
		state,
		size = '0.5rem',
		hollow = false
	}: {
		state: 'good' | 'warn' | 'crit' | 'idle';
		size?: string;
		/** A ring: for what the system does not have at all. */
		hollow?: boolean;
	} = $props();
</script>

<span class="dot" class:hollow style:--size={size} style:--dot="var(--color-{state})"></span>

<style>
	.dot {
		flex-shrink: 0;
		width: var(--size);
		height: var(--size);
		border-radius: var(--radius-full);
		background: var(--dot);

		&.hollow {
			border: 1.5px solid var(--dot);
			background: none;
		}
	}
</style>
