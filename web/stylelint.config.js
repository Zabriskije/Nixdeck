// Space, text size, sizes and radii come from the tokens on :root in src/app.css, never a length
// written by hand (a width set by what a component holds is a custom property named for it); the
// space between blocks from what holds them; a page styles nothing.
import marginFromParent from './stylelint/margin-from-parent.js';
import pageComposes from './stylelint/page-composes.js';
import textWithLeading from './stylelint/text-with-leading.js';

const tokenOnly = ['px', 'rem'];

/** @type {import('stylelint').Config} */
export default {
	plugins: [marginFromParent, pageComposes, textWithLeading],
	overrides: [{ files: ['**/*.svelte'], customSyntax: 'postcss-html' }],
	rules: {
		'sysdeck/margin-from-parent': true,
		'sysdeck/page-composes': true,
		'sysdeck/text-with-leading': true,
		'declaration-property-unit-disallowed-list': {
			'/^(padding|margin|gap|row-gap|column-gap|inset|top|right|bottom|left)/': tokenOnly,
			'/^(font-size|line-height)$/': tokenOnly,
			'/^(min-|max-)?(height|block-size|width|inline-size)$/': tokenOnly,
			'/^border(-[a-z]+)*-radius$/': tokenOnly
		}
	}
};
