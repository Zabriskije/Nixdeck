// Space, text size, sizes and radii come from the tokens on :root in src/app.css, never a length
// written by hand (a width set by what a component holds is a custom property named for it); the
// space between blocks from what holds them; what fits a box to what it shows lives in a shared
// component; a page styles nothing.
import fitInComponents from './stylelint/fit-in-components.js';
import marginFromParent from './stylelint/margin-from-parent.js';
import pageComposes from './stylelint/page-composes.js';
import textWithLeading from './stylelint/text-with-leading.js';

const tokenOnly = ['px', 'rem'];

/** @type {import('stylelint').Config} */
export default {
	plugins: [fitInComponents, marginFromParent, pageComposes, textWithLeading],
	overrides: [{ files: ['**/*.svelte'], customSyntax: 'postcss-html' }],
	rules: {
		'nixdeck/fit-in-components': true,
		'nixdeck/margin-from-parent': true,
		'nixdeck/page-composes': true,
		'nixdeck/text-with-leading': true,
		'declaration-property-unit-disallowed-list': {
			'/^(padding|margin|gap|row-gap|column-gap|inset|top|right|bottom|left)/': tokenOnly,
			'/^(font-size|line-height)$/': tokenOnly,
			'/^(min-|max-)?(height|block-size|width|inline-size)$/': tokenOnly,
			'/^border(-[a-z]+)*-radius$/': tokenOnly
		}
	}
};
