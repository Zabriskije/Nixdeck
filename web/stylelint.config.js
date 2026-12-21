// Space, text size and fixed heights come from the tokens on :root in src/app.css, never a
// length written by hand.
const tokenOnly = ['px', 'rem'];

/** @type {import('stylelint').Config} */
export default {
	overrides: [{ files: ['**/*.svelte'], customSyntax: 'postcss-html' }],
	rules: {
		'declaration-property-unit-disallowed-list': {
			'/^(padding|margin|gap|row-gap|column-gap|inset|top|right|bottom|left)/': tokenOnly,
			'/^(font-size|line-height)$/': tokenOnly,
			'/^(min-|max-)?(height|block-size)$/': tokenOnly
		}
	}
};
