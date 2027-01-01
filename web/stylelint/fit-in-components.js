// What fits a box to what it shows (text trimmed to its letters, a margin pulled past a padding)
// lives in a shared component or in src/app.css, never at a call site, so nobody has to remember it.
import stylelint from 'stylelint';

const name = 'nixdeck/fit-in-components';
const messages = stylelint.utils.ruleMessages(name, {
	rejected: (prop) =>
		`${prop} fits a box to what it shows: do it inside a shared component (src/lib/components)`
});

const shared = (file) => /[\\/]src[\\/](lib[\\/]components[\\/]|app\.css$)/.test(file);
const negative = (value) => /(^|[\s(,])-(?!-)|calc\(\s*-/.test(value);

const rule = (on) => (root, result) => {
	if (!on || shared(root.source?.input.file ?? '')) return;
	root.walkDecls((decl) => {
		const fits =
			decl.prop.startsWith('text-box') || (decl.prop.startsWith('margin') && negative(decl.value));
		if (!fits) return;
		stylelint.utils.report({
			ruleName: name,
			result,
			node: decl,
			message: messages.rejected(decl.prop)
		});
	});
};

rule.ruleName = name;
rule.messages = messages;
export default stylelint.createPlugin(name, rule);
