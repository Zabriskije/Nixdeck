// A page puts components together and styles nothing itself: what it would style belongs to a
// component (in the page's folder when only it uses one) or to a shared class in src/app.css.
import stylelint from 'stylelint';

const name = 'nixdeck/page-composes';
const messages = stylelint.utils.ruleMessages(name, {
	rejected: 'A page styles nothing: move this to a component, or to a shared class in app.css'
});

const rule = (on) => (root, result) => {
	if (!on || !/[\\/]\+page\.svelte$/.test(root.source?.input.file ?? '')) return;
	root.walkRules((node) => {
		stylelint.utils.report({ ruleName: name, result, node, message: messages.rejected });
	});
};

rule.ruleName = name;
rule.messages = messages;
export default stylelint.createPlugin(name, rule);
