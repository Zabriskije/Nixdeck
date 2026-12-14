<script lang="ts">
	let { state, size = '0.5rem' }: { state: 'good' | 'warn' | 'crit' | 'idle'; size?: string } =
		$props();
</script>

<span class="dot" style:--size={size} style:background="var(--color-{state})"></span>

<style>
	.dot {
		flex-shrink: 0;
		width: var(--size);
		height: var(--size);
		border-radius: var(--radius-full);
	}
</style>
