<script lang="ts">
	import { LoadingIcon } from '#lib/icons.ts';

	let {
		placeholder = false
	}: {
		/**
		 * Stands in for content still to come: large and faint, in the middle of what holds it, and
		 * shown only once the wait is long enough to notice, so a quick answer does not flash it.
		 */
		placeholder?: boolean;
	} = $props();
</script>

<!-- The loading glyph, which moves by itself; sized by the font like every icon. -->
<span class={['spinner', { placeholder }]} role="status" aria-label="Loading"><LoadingIcon /></span>

<style>
	.spinner {
		display: inline-flex;
	}

	.placeholder {
		margin: auto;
		font-size: var(--space-10);
		color: var(--color-muted);
		animation: appear 0.2s ease-out 0.3s both;
	}

	@keyframes appear {
		from {
			opacity: 0;
		}
		to {
			opacity: 1;
		}
	}
</style>
