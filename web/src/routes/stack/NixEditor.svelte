<!-- A Nix file in CodeMirror, in the app's colors and font. -->
<script lang="ts">
	import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
	import {
		HighlightStyle,
		indentUnit,
		syntaxHighlighting,
		syntaxTree,
		bracketMatching
	} from '@codemirror/language';
	import { linter, type Diagnostic } from '@codemirror/lint';
	import {
		Compartment,
		EditorState,
		RangeSet,
		RangeSetBuilder,
		StateEffect,
		StateField
	} from '@codemirror/state';
	import {
		Decoration,
		EditorView,
		GutterMarker,
		ViewPlugin,
		gutterLineClass,
		type DecorationSet,
		drawSelection,
		highlightActiveLine,
		highlightActiveLineGutter,
		keymap,
		lineNumbers
	} from '@codemirror/view';
	import { tags } from '@lezer/highlight';
	import { nix } from '@replit/codemirror-lang-nix';
	import { untrack } from 'svelte';
	import { checkNix, type Problem } from '#lib/api.ts';

	let {
		value = $bindable(),
		problem = $bindable(null),
		readonly = false
	}: {
		value: string;
		/** What is wrong in the text, checked a moment after typing stops. */
		problem?: Problem | null;
		/** Shown, not edited. */
		readonly?: boolean;
	} = $props();

	// The line of the problem, its number in red: where it starts, moved along with the edits.
	const markLine = StateEffect.define<number | null>();
	const problemLine = StateField.define<number | null>({
		create: () => null,
		update(at, tr) {
			for (const e of tr.effects) if (e.is(markLine)) return e.value;
			return at === null ? null : tr.changes.mapPos(at);
		}
	});
	class RedNumber extends GutterMarker {
		elementClass = 'cm-problem-line';
	}
	const redNumber = new RedNumber();
	const problemNumber = gutterLineClass.compute([problemLine], (state) => {
		const at = state.field(problemLine);
		return at === null ? RangeSet.empty : RangeSet.of(redNumber.range(state.doc.lineAt(at).from));
	});

	const check = linter(
		async (view) => {
			const doc = view.state.doc;
			const found = await checkNix(doc.toString());
			if (view.state.doc !== doc) return [];
			problem = found ?? null;
			if (!found) {
				view.dispatch({ effects: markLine.of(null) });
				return [];
			}
			const line = doc.line(Math.min(Math.max(found.line, 1), doc.lines));
			const from = Math.min(line.from + found.column - 1, line.to);
			view.dispatch({ effects: markLine.of(from) });
			const wrong: Diagnostic = {
				from,
				to: Math.min(from + 1, line.to),
				severity: 'error',
				message: found.message
			};
			return [wrong];
		},
		{ delay: 500 }
	);

	const colors = HighlightStyle.define([
		{ tag: tags.comment, color: 'var(--color-code-comment)' },
		{ tag: [tags.keyword, tags.bool, tags.null], color: 'var(--color-code-keyword)' },
		{ tag: tags.controlKeyword, color: 'var(--color-code-control)' },
		{ tag: [tags.string, tags.literal, tags.url], color: 'var(--color-code-string)' },
		{ tag: tags.number, color: 'var(--color-code-number)' },
		{ tag: tags.propertyName, color: 'var(--color-code-variable)' }
	]);

	// Each bracket in the color of its depth, three in turn. In a string, `${` opens like `{`.
	const opens = new Set(['{', '[', '(']);
	const closes = new Set(['}', ']', ')']);
	const depthMarks = [1, 2, 3].map((n) => Decoration.mark({ class: `cm-bracket-${n}` }));
	function bracketColors(state: EditorState): DecorationSet {
		const marks = new RangeSetBuilder<Decoration>();
		let depth = 0;
		const mark = (from: number, to: number) =>
			marks.add(from, to, depthMarks[((depth % 3) + 3) % 3]);
		syntaxTree(state).iterate({
			enter: (n) => {
				if (n.name === 'Interpolation') {
					mark(n.from, n.from + 2);
					depth++;
				} else if (opens.has(n.name)) {
					mark(n.from, n.to);
					depth++;
				} else if (closes.has(n.name)) {
					depth--;
					mark(n.from, n.to);
				}
			}
		});
		return marks.finish();
	}
	const brackets = ViewPlugin.define(
		(view) => ({
			decorations: bracketColors(view.state),
			update(u) {
				if (u.docChanged || syntaxTree(u.state) !== syntaxTree(u.startState))
					this.decorations = bracketColors(u.state);
			}
		}),
		{ decorations: (p) => p.decorations }
	);

	const look = EditorView.theme({
		'&': {
			flex: '0 1 auto',
			minHeight: 0,
			color: 'var(--color-code-text)',
			backgroundColor: 'transparent'
		},
		'&.cm-focused': { outline: 'none' },
		'.cm-scroller': {
			fontFamily: 'var(--font-mono)',
			fontSize: '0.8125rem',
			lineHeight: '1.6',
			fontVariantLigatures: 'none',
			// As tall as the file, up to 42 lines; shorter when the page has less room.
			maxHeight: 'calc(42lh + 1.5rem)'
		},
		'.cm-content': { caretColor: 'var(--color-text)', padding: '0.75rem 0' },
		'.cm-cursor': { borderLeftColor: 'var(--color-text)' },
		'.cm-gutters': {
			border: 'none',
			backgroundColor: 'transparent',
			color: 'var(--color-code-line-number)'
		},
		'.cm-lineNumbers .cm-gutterElement': { paddingInlineStart: 'calc(0.5rem + 5px)' },
		'.cm-activeLineGutter': { color: 'var(--color-code-line-number-active)' },
		'.cm-problem-line': { color: 'var(--color-crit)' },
		'.cm-lintRange-error': {
			backgroundImage: 'none',
			textDecoration: 'underline wavy var(--color-crit)',
			textUnderlineOffset: '3px'
		},
		'.cm-lintPoint-error:after': { borderBottomColor: 'var(--color-crit)' },
		'.cm-tooltip': {
			border: '1px solid var(--color-border)',
			borderRadius: 'var(--radius-md)',
			backgroundColor: 'var(--color-popover)',
			color: 'var(--color-text)',
			overflow: 'hidden'
		},
		'.cm-diagnostic': {
			padding: '0.375rem 0.75rem',
			fontFamily: 'var(--font-sans)',
			fontSize: '0.8125rem'
		},
		'.cm-diagnostic-error': { borderLeft: '3px solid var(--color-crit)' },
		'.cm-bracket-1, .cm-bracket-1 > span': { color: 'var(--color-code-bracket-1)' },
		'.cm-bracket-2, .cm-bracket-2 > span': { color: 'var(--color-code-bracket-2)' },
		'.cm-bracket-3, .cm-bracket-3 > span': { color: 'var(--color-code-bracket-3)' },
		'.cm-activeLine, .cm-activeLineGutter': {
			backgroundColor: 'color-mix(in oklch, var(--color-accent) 60%, transparent)'
		},
		'.cm-selectionBackground, &.cm-focused .cm-selectionBackground': {
			backgroundColor: 'color-mix(in oklch, var(--color-ansi-blue) 25%, transparent) !important'
		},
		'.cm-matchingBracket': {
			backgroundColor: 'color-mix(in oklch, var(--color-muted) 25%, transparent)',
			outline: 'none'
		}
	});

	let view: EditorView | undefined;
	const locked = new Compartment();
	const lock = (on: boolean) => EditorState.readOnly.of(on);

	$effect(() => {
		const on = readonly;
		view?.dispatch({ effects: locked.reconfigure(lock(on)) });
	});

	// A value set from outside, such as the file restored, replaces the text.
	$effect(() => {
		const text = value;
		if (view && text !== view.state.doc.toString())
			view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } });
	});

	function editor(node: HTMLElement) {
		view = new EditorView({
			parent: node,
			state: EditorState.create({
				doc: untrack(() => value),
				extensions: [
					locked.of(lock(untrack(() => readonly))),
					lineNumbers(),
					highlightActiveLine(),
					highlightActiveLineGutter(),
					drawSelection(),
					bracketMatching(),
					history(),
					indentUnit.of('  '),
					EditorState.tabSize.of(2),
					keymap.of([
						// Changes are kept as they are typed: not the browser's "save page".
						{ key: 'Mod-s', preventDefault: true, run: () => true },
						indentWithTab,
						...defaultKeymap,
						...historyKeymap
					]),
					EditorView.lineWrapping,
					nix(),
					syntaxHighlighting(colors),
					brackets,
					problemLine,
					problemNumber,
					check,
					look,
					EditorView.updateListener.of((u) => {
						if (u.docChanged) value = u.state.doc.toString();
					})
				]
			})
		});
		view.focus();
		return () => {
			view?.destroy();
			view = undefined;
		};
	}
</script>

<div class="editor" {@attach editor}></div>

<style>
	.editor {
		display: flex;
		flex-direction: column;
		min-height: 0;
	}
</style>
