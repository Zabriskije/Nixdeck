<!-- A Nix file in CodeMirror, in the app's colors and font. -->
<script lang="ts">
	import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
	import {
		HighlightStyle,
		indentUnit,
		syntaxHighlighting,
		bracketMatching
	} from '@codemirror/language';
	import { EditorState } from '@codemirror/state';
	import {
		EditorView,
		drawSelection,
		highlightActiveLine,
		highlightActiveLineGutter,
		keymap,
		lineNumbers
	} from '@codemirror/view';
	import { tags } from '@lezer/highlight';
	import { nix } from '@replit/codemirror-lang-nix';
	import { untrack } from 'svelte';

	let {
		value = $bindable(),
		onsave
	}: {
		value: string;
		/** ⌘S or Ctrl+S. */
		onsave: () => void;
	} = $props();

	const colors = HighlightStyle.define([
		{ tag: tags.comment, color: 'var(--color-muted)', fontStyle: 'italic' },
		{
			tag: [tags.keyword, tags.controlKeyword, tags.definitionKeyword],
			color: 'var(--color-ansi-magenta)'
		},
		{ tag: [tags.string, tags.special(tags.string)], color: 'var(--color-ansi-green)' },
		{ tag: [tags.number, tags.bool, tags.null, tags.atom], color: 'var(--color-ansi-yellow)' },
		{ tag: [tags.propertyName, tags.attributeName], color: 'var(--color-ansi-blue)' },
		{ tag: [tags.function(tags.variableName), tags.url], color: 'var(--color-ansi-cyan)' },
		{ tag: tags.invalid, color: 'var(--color-crit)' }
	]);

	const look = EditorView.theme({
		'&': { height: '100%', color: 'var(--color-text)', backgroundColor: 'transparent' },
		'&.cm-focused': { outline: 'none' },
		'.cm-scroller': {
			fontFamily: 'var(--font-mono)',
			fontSize: '0.8125rem',
			lineHeight: '1.6',
			fontVariantLigatures: 'none'
		},
		'.cm-content': { caretColor: 'var(--color-text)', padding: '0.75rem 0' },
		'.cm-cursor': { borderLeftColor: 'var(--color-text)' },
		'.cm-gutters': {
			border: 'none',
			backgroundColor: 'transparent',
			color: 'var(--color-muted)',
			paddingInlineStart: '0.5rem'
		},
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

	function editor(node: HTMLElement) {
		const view = new EditorView({
			parent: node,
			state: EditorState.create({
				doc: untrack(() => value),
				extensions: [
					lineNumbers(),
					highlightActiveLine(),
					highlightActiveLineGutter(),
					drawSelection(),
					bracketMatching(),
					history(),
					indentUnit.of('  '),
					EditorState.tabSize.of(2),
					keymap.of([
						{
							key: 'Mod-s',
							preventDefault: true,
							run: () => {
								onsave();
								return true;
							}
						},
						indentWithTab,
						...defaultKeymap,
						...historyKeymap
					]),
					nix(),
					syntaxHighlighting(colors),
					look,
					EditorView.updateListener.of((u) => {
						if (u.docChanged) value = u.state.doc.toString();
					})
				]
			})
		});
		view.focus();
		return () => view.destroy();
	}
</script>

<div class="editor" {@attach editor}></div>

<style>
	.editor {
		height: 100%;
		min-height: 0;
	}
</style>
