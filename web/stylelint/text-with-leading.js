// A text size comes with its line height, as the tokens pair them: set alone, the line height
// is the parent's, a size off the pair.
import stylelint from 'stylelint';

const name = 'sysdeck/text-with-leading';
const messages = stylelint.utils.ruleMessages(name, {
	missing: (size) =>
		`font-size: var(--text-${size}) needs line-height: var(--leading-${size}) beside it (or 1, for a line trimmed to its letters)`,
	wrong: (size, value) =>
		`line-height: ${value} is not the pair of --text-${size}: var(--leading-${size}), or 1`
});

const rule = (on) => (root, result) => {
	if (!on) return;
	root.walkDecls('font-size', (decl) => {
		const size = /^var\(--text-([a-z0-9]+)\)$/.exec(decl.value.trim())?.[1];
		if (!size) return;
		const leading = decl.parent.nodes.find((n) => n.type === 'decl' && n.prop === 'line-height');
		if (!leading) {
			stylelint.utils.report({
				ruleName: name,
				result,
				node: decl,
				message: messages.missing(size)
			});
			return;
		}
		const value = leading.value.trim();
		if (value === '1' || value === `var(--leading-${size})`) return;
		stylelint.utils.report({
			ruleName: name,
			result,
			node: leading,
			message: messages.wrong(size, value)
		});
	});
};

rule.ruleName = name;
rule.messages = messages;
export default stylelint.createPlugin(name, rule);
