<!-- A whole number within a range, typed or stepped: a text field with steppers of its own, as the
     browsers' spinners differ from one to the next. It takes only digits, as many as its highest
     has; what is typed counts on Enter or on leaving the field, kept within the range; a held
     stepper counts once let go. -->
<script lang="ts">
	import { onDestroy } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import Input from '#lib/components/Input.svelte';
	import { DecreaseIcon, IncreaseIcon } from '#lib/icons.ts';

	type Props = Omit<
		HTMLInputAttributes,
		'value' | 'type' | 'min' | 'max' | 'step' | 'onchange' | 'size' | 'maxlength'
	> & {
		value: number;
		min: number;
		max: number;
		/** A new value, within the range. */
		onchange: (value: number) => void;
		invalid?: boolean;
	};
	let { value, min, max, onchange, invalid, disabled, ...rest }: Props = $props();

	// What the field shows: the value, or what is being typed or stepped to.
	let text = $derived(String(value));

	const within = (n: number) => Math.min(max, Math.max(min, n));

	function commit() {
		const n = Number(text.trim());
		if (text.trim() === '' || !Number.isInteger(n)) {
			text = String(value);
			return;
		}
		const next = within(n);
		text = String(next);
		if (next !== value) onchange(next);
	}

	function stepBy(direction: 1 | -1) {
		const n = Number(text);
		text = String(within((Number.isInteger(n) ? n : value) + direction));
	}

	// Held, a stepper steps once, then again and again after a moment, until it is let go.
	let holding: ReturnType<typeof setTimeout> | undefined;
	let held = false;
	function hold(e: PointerEvent, direction: 1 | -1) {
		// The field keeps the focus, if it had it.
		e.preventDefault();
		if (e.button !== 0) return;
		held = true;
		// At an end its button turns disabled, and a disabled button hears no letting go: it ends there.
		const step = () => {
			stepBy(direction);
			const n = Number(text);
			if (n <= min || n >= max) release();
			return held;
		};
		const repeat = () => {
			if (step()) holding = setTimeout(repeat, 60);
		};
		if (step()) holding = setTimeout(repeat, 400);
	}
	function release() {
		clearTimeout(holding);
		if (!held) return;
		held = false;
		commit();
	}
	onDestroy(() => clearTimeout(holding));

	const current = $derived(Number(text));
	const digits = $derived(String(max).length);
</script>

<Input
	{...rest}
	class="number-input"
	chars={digits}
	type="text"
	inputmode="numeric"
	role="spinbutton"
	autocomplete="off"
	maxlength={digits}
	aria-valuemin={min}
	aria-valuemax={max}
	aria-valuenow={Number.isInteger(current) ? current : undefined}
	{invalid}
	{disabled}
	value={text}
	oninput={(e) => {
		const typed = e.currentTarget.value.replace(/\D/g, '').slice(0, digits);
		if (typed !== e.currentTarget.value) e.currentTarget.value = typed;
		text = typed;
	}}
	onchange={commit}
	onkeydown={(e) => {
		if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
		e.preventDefault();
		stepBy(e.key === 'ArrowUp' ? 1 : -1);
		commit();
	}}
>
	{#snippet end()}
		<!-- Out of the tab order: the arrow keys in the field do the same. -->
		<span class="steps">
			<button
				type="button"
				tabindex="-1"
				aria-label="Increase"
				disabled={disabled || current >= max}
				onpointerdown={(e) => hold(e, 1)}
				onpointerup={release}
				onpointerleave={release}
				onpointercancel={release}
			>
				<IncreaseIcon />
			</button>
			<button
				type="button"
				tabindex="-1"
				aria-label="Decrease"
				disabled={disabled || current <= min}
				onpointerdown={(e) => hold(e, -1)}
				onpointerup={release}
				onpointerleave={release}
				onpointercancel={release}
			>
				<DecreaseIcon />
			</button>
		</span>
	{/snippet}
</Input>

<style>
	/* The steppers' sizes, and the room between the digits and the arrows drawn: the same as
	   before the digits. Lucide draws its chevrons across the middle half of their box, so the
	   arrow starts a quarter of the icon in from it. */
	:global(.number-input) {
		--step-width: var(--space-6);
		--step-icon: var(--icon-size-sm);
		--step-gap: var(--pad-start);
		--end-room: calc(
			var(--end-inset) + var(--step-width) - (var(--step-width) - var(--step-icon)) / 2 -
				var(--step-icon) / 4 + var(--step-gap)
		);
	}

	/* As far from the field's top and bottom as from its end. */
	.steps {
		display: grid;
		grid-template-rows: 1fr 1fr;
		gap: var(--space-px);
		height: calc(var(--control-height) - 2 * var(--end-inset));
	}

	button {
		display: grid;
		place-items: center;
		width: var(--step-width);
		padding: 0;
		border: 0;
		border-radius: var(--radius-sm);
		background: transparent;
		color: var(--color-muted);

		:global(svg) {
			width: var(--step-icon);
			height: var(--step-icon);
		}

		@media (hover: hover) {
			&:hover:not(:disabled) {
				background: color-mix(in srgb, var(--color-accent) 70%, transparent);
				color: var(--color-text);
			}
		}
		&:disabled {
			opacity: 0.4;
		}
	}
</style>
