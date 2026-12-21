// The space between blocks comes from what holds them (gap, padding), never from a margin of
// their own: a margin is 0, auto, or negative (pulled past a padding).
import stylelint from 'stylelint';

const name = 'sysdeck/margin-from-parent';
const messages = stylelint.utils.ruleMessages(name, {
	rejected: (prop, part) =>
		`${prop}: ${part} spaces a block from outside it: put a gap or a padding on what holds it`
});

/** The value's parts at the top level: `0 calc(-1 * x)` is two. */
function parts(value) {
	const out = [];
	let depth = 0;
	let part = '';
	for (const c of value.trim()) {
		if (c === '(') depth++;
		if (c === ')') depth--;
		if (/\s/.test(c) && depth === 0) {
			if (part) out.push(part);
			part = '';
		} else part += c;
	}
	if (part) out.push(part);
	return out;
}

const allowed = (part) =>
	/^(0|auto|inherit|initial|unset)$/.test(part) || part.startsWith('-') || /^calc\(\s*-/.test(part);

const rule = (on) => (root, result) => {
	if (!on) return;
	root.walkDecls(/^margin/, (decl) => {
		for (const part of parts(decl.value)) {
			if (allowed(part)) continue;
			stylelint.utils.report({
				ruleName: name,
				result,
				node: decl,
				message: messages.rejected(decl.prop, part)
			});
		}
	});
};

rule.ruleName = name;
rule.messages = messages;
export default stylelint.createPlugin(name, rule);
