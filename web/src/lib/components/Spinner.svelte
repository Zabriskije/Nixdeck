<script lang="ts">
	import { LoadingIcon } from '#lib/icons.ts';
</script>

<!-- The loading glyph, turning; sized by the font like every icon. -->
<span class="spinner" role="status" aria-label="Loading"><LoadingIcon /></span>

<style>
	.spinner {
		display: inline-flex;
		animation: spin 1s linear infinite;
	}

	@keyframes spin {
		to {
			rotate: 360deg;
		}
	}
</style>
