<!-- The arrow of what opens below it: turns over while the control holding it is open (`aria-expanded`). -->
<script lang="ts">
	import { CaretIcon } from '#lib/icons.ts';
</script>

<CaretIcon class="icon caret" />

<style>
	:global([aria-expanded='true'] > .caret) {
		rotate: 180deg;
	}
</style>
