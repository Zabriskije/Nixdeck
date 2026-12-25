// Reading log lines: how serious one is, and the colors an app wrote into it.

/** The lines with those that just came. While the newest are in view, at most `keep` stay, the
 *  oldest going first; scrolled up, none goes: they may be the ones being read. */
export function append<T>(lines: T[], batch: T[], keep: number, following: boolean): T[] {
	const all = [...lines, ...batch];
	return following ? all.slice(-keep) : all;
}

export type Level = 'error' | 'warn';

const levels: Record<string, Level> = {
	emerg: 'error',
	alert: 'error',
	crit: 'error',
	critical: 'error',
	fatal: 'error',
	panic: 'error',
	error: 'error',
	err: 'error',
	warn: 'warn',
	warning: 'warn'
};

/** A level the line names as such: `"level":"error"`, `level=warn`, `lvl: error`… */
const field = /["']?\b(?:level|lvl|severity|loglevel)["']?\s*[:=]\s*["']?([a-z]+)/i;
/** A level word in capitals, or in brackets: ERROR, [warn], <crit>… */
const word = /\b(EMERG|ALERT|CRIT(?:ICAL)?|FATAL|PANIC|ERROR|ERR|WARN(?:ING)?)\b|[[<]([a-z]+)[\]>]/;
/** A line that starts with the level: "error: …", "Warning: …". */
const lead = /^(error|fatal|panic|warning|warn)\b:?/i;

/** How serious a line says it is, from its text: the stream it came on does not tell. */
export function level(line: string): Level | undefined {
	const text = plain(line);
	const named = field.exec(text);
	if (named) return levels[named[1].toLowerCase()];
	if (/: Failed with result '/.test(text)) return 'error';
	const m = word.exec(text) ?? lead.exec(text);
	return m ? levels[(m[1] ?? m[2]).toLowerCase()] : undefined;
}

const colors = ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'];

/** A run of text in one style; color is a CSS color. */
export type Segment = { text: string; color?: string; bold?: boolean; dim?: boolean };

// Every escape sequence; only the color ones (ending in m) change the style.
// oxlint-disable-next-line no-control-regex -- the escape character is what it looks for.
const escape = /\x1b\[([0-9;?]*)([A-Za-z])|\x1b[^[]/g;

/** The line without its escape sequences. */
export function plain(line: string): string {
	return line.replace(escape, '');
}

/** The line in runs of one style, from the colors the app wrote in it. */
export function segments(line: string): Segment[] {
	const out: Segment[] = [];
	let style: Omit<Segment, 'text'> = {};
	let at = 0;
	for (const m of line.matchAll(escape)) {
		if (m.index > at) out.push({ text: line.slice(at, m.index), ...style });
		at = m.index + m[0].length;
		if (m[2] !== 'm') continue;
		const codes = (m[1] || '0').split(';').map(Number);
		for (let i = 0; i < codes.length; i++) {
			const c = codes[i];
			if (c === 0) style = {};
			else if (c === 1) style = { ...style, bold: true };
			else if (c === 2) style = { ...style, dim: true };
			else if (c === 22) style = { ...style, bold: false, dim: false };
			else if (c === 39) style = { ...style, color: undefined };
			else if ((c >= 30 && c <= 37) || (c >= 90 && c <= 97))
				style = { ...style, color: `var(--color-ansi-${colors[c % 10]})` };
			// 256 colors and true colors: their numbers are not codes of their own.
			else if (c === 38 || c === 48) i += codes[i + 1] === 5 ? 2 : 4;
		}
	}
	if (at < line.length) out.push({ text: line.slice(at), ...style });
	return out.filter((s) => s.text);
}
