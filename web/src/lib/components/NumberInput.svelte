<!-- A whole number within a range, typed or stepped. It takes only digits, as many as its highest
     has. -->
<script lang="ts">
	import StepInput, { type StepProps } from './StepInput.svelte';

	let { min, max, ...rest }: StepProps<number> & { min: number; max: number } = $props();
</script>

<StepInput
	{...rest}
	{min}
	{max}
	chars={String(max).length}
	read={(text) => (text ? Number(text) : undefined)}
	write={String}
	clean={(typed) => typed.replace(/\D/g, '')}
	next={(n, direction) => n + direction}
/>
