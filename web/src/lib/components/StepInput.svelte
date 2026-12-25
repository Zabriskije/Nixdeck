<!-- A value typed or stepped, shared by NumberInput and TimeInput: a text field with steppers of its
     own, as the browsers' differ from one to the next. What is typed counts on Enter or on leaving
     the field, kept within the range; a held stepper counts once let go. -->
<script lang="ts" module>
	import type { HTMLInputAttributes } from 'svelte/elements';

	/** What the fields made from this one take. */
	export type StepProps<T> = Omit<
		HTMLInputAttributes,
		'value' | 'type' | 'min' | 'max' | 'step' | 'onchange' | 'size' | 'maxlength'
	> & {
		value: T;
		/** A new value, within the range. */
		onchange: (value: T) => void;
		invalid?: boolean;
	};
</script>

<script lang="ts">
	import { onDestroy } from 'svelte';
	import Input from '#lib/components/Input.svelte';
	import { DecreaseIcon, IncreaseIcon } from '#lib/icons.ts';

	type Props = StepProps<number> & {
		min: number;
		max: number;
		/** The most characters it holds, and its width. */
		chars: number;
		/** The value a text says, if any, and the text of a value. */
		read: (text: string) => number | undefined;
		write: (value: number) => string;
		/** What is left of a text as it is typed. */
		clean: (typed: string) => string;
		/** The value a step away. */
		next: (value: number, direction: 1 | -1) => number;
		/** Past an end, a step goes on from the other. */
		wraps?: boolean;
	};
	let {
		value,
		min,
		max,
		chars,
		read,
		write,
		clean,
		next,
		wraps = false,
		onchange,
		invalid,
		disabled,
		...rest
	}: Props = $props();

	// What the field shows: the value, or what is being typed or stepped to.
	let text = $derived(write(value));
	const current = $derived(read(text));

	const within = (n: number) => Math.min(max, Math.max(min, n));
	const atEnd = (direction: 1 | -1) =>
		!wraps && current !== undefined && (direction > 0 ? current >= max : current <= min);

	function commit() {
		const kept = within(current ?? value);
		text = write(kept);
		if (kept !== value) onchange(kept);
	}

	function stepBy(direction: 1 | -1) {
		text = write(within(next(current ?? value, direction)));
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
			if (atEnd(-1) || atEnd(1)) release();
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
</script>

<Input
	{...rest}
	class="step-input"
	{chars}
	type="text"
	inputmode="numeric"
	role="spinbutton"
	autocomplete="off"
	maxlength={chars}
	aria-valuemin={min}
	aria-valuemax={max}
	aria-valuenow={current}
	aria-valuetext={text}
	{invalid}
	{disabled}
	value={text}
	oninput={(e) => {
		const typed = clean(e.currentTarget.value).slice(0, chars);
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
				disabled={disabled || atEnd(1)}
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
				disabled={disabled || atEnd(-1)}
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
	:global(.step-input) {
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
		height: var(--end-height);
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
				background: var(--color-hover);
				color: var(--color-text);
			}
		}
		&:disabled {
			opacity: var(--opacity-dim);
		}
	}
</style>
