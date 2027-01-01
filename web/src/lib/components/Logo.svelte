<script lang="ts">
	import logo from '#lib/assets/brand/nixdeck-logo.svg?raw';
</script>

<!-- The app's logo, in the text's color but for its own. What holds it says its name, and may set
     its height with --logo-height. Inline, as an <img> would not take the color. -->
<span aria-hidden="true">{@html logo}</span>

<style>
	span {
		display: block;
	}

	span :global(svg) {
		display: block;
		width: auto;
		height: var(--logo-height, var(--space-4));
	}
</style>
