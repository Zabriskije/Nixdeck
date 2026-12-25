<!-- A time of day as the server writes it (`04:30`), on 24 hours whatever the browser's language,
     typed or stepped by half hours, around midnight too. -->
<script lang="ts">
	import { minutesOf, timeOf } from '#lib/format.ts';
	import StepInput, { type StepProps } from './StepInput.svelte';

	let { value, onchange, ...rest }: StepProps<string> = $props();

	const day = 24 * 60;
	const half = 30;
	/** The next half hour, or the one before. */
	const next = (n: number, direction: 1 | -1) =>
		((direction > 0 ? Math.floor(n / half) + 1 : Math.ceil(n / half) - 1) * half + day) % day;
</script>

<StepInput
	{...rest}
	value={minutesOf(value) ?? 0}
	min={0}
	max={day - 1}
	chars={5}
	read={minutesOf}
	write={timeOf}
	clean={(typed) => typed.replace(/[^\d:]/g, '')}
	{next}
	wraps
	onchange={(n) => onchange(timeOf(n))}
/>
