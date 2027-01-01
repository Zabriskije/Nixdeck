// Writes licenses.txt, which the About page opens: the license of all the app ships, in full, as
// many ask of who hands the software out. With --check, says whether it is up to date.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

type Shipped = { name: string; text: string };

const WEB = path.dirname(import.meta.dirname);
const OUT = path.join(WEB, 'src/routes/settings/about/licenses.txt');

/** Development packages whose code the build brings into the page. */
const BUILT_IN = ['@sveltejs/kit', 'devalue', 'svelte'];

/** What comes without its license, kept in licenses/. */
const KEPT = {
	Go: 'go.txt',
	'Geist Mono (font)': 'geist-mono.txt',
	'Inter (font)': 'inter.txt',
	'Lucide (icons)': 'lucide.txt',
	'Simple Icons (icons)': 'simple-icons.txt',
	'SVG Spinners (icons)': 'svg-spinners.txt'
};

const run = (command: string, args: string[], options = {}) =>
	execFileSync(command, args, { encoding: 'utf8', maxBuffer: 1 << 26, ...options });

const read = (...file: string[]) =>
	fs
		.readFileSync(path.join(...file), 'utf8')
		.replace(/\r\n/g, '\n')
		.replace(/[ \t]+$/gm, '')
		.replace(/^\n+|\s+$/g, '');

/** The licenses and notices at the top of a package's folder. edl-v10 is the one of the Eclipse
 *  project's two that goes with the AGPL. */
function texts(name: string, dir: string) {
	const files = fs
		.readdirSync(dir)
		.filter((f) => /^(licen[cs]e|copying|notice)([.-]\w+)?$|^edl-v10$/i.test(f))
		.sort();
	if (!files.some((f) => !/^notice/i.test(f))) throw new Error(`${name}: no license file`);
	return files.map((f) => read(dir, f)).join('\n\n');
}

function goModules(): Shipped[] {
	const format = '{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}';
	const out = run('go', ['list', '-deps', '-f', format, './cmd/nixdeck'], {
		cwd: path.dirname(WEB),
		env: { ...process.env, GOOS: 'linux', GOARCH: 'amd64', CGO_ENABLED: '0' }
	});
	return [...new Set(out.split('\n').filter(Boolean))].map((line) => {
		const [name, version, dir] = line.split('\t');
		return { name: `${name} ${version}`, text: texts(name, dir) };
	});
}

function packages(): Shipped[] {
	const list = (group: string) =>
		Object.values(
			JSON.parse(run('pnpm', ['licenses', 'list', '--json', group], { cwd: WEB })) as Record<
				string,
				{ name: string; versions: string[]; paths: string[] }[]
			>
		).flat();
	const dev = list('--dev').filter((p) => BUILT_IN.includes(p.name));
	const missing = BUILT_IN.filter((n) => !dev.some((p) => p.name === n));
	if (missing.length) throw new Error(`not installed: ${missing.join(', ')}`);
	return [...list('--prod'), ...dev].flatMap((p) =>
		p.versions.map((version, i) => ({
			name: `${p.name} ${version}`,
			text: texts(p.name, p.paths[i])
		}))
	);
}

const kept = Object.entries(KEPT).map(([name, file]) => ({
	name,
	text: read(WEB, 'licenses', file)
}));

// Those with the same text, word for word, share it.
const shared = new Map<string, string[]>();
for (const { name, text } of [...goModules(), ...packages(), ...kept].sort((a, b) =>
	a.name.localeCompare(b.name, 'en')
))
	shared.set(text, [...(shared.get(text) ?? []), name]);

const line = '='.repeat(80);
const text = [...shared]
	.map(([text, names]) => `${line}\n${names.join('\n')}\n${line}\n\n${text}\n`)
	.join('\n\n');

if (!process.argv.includes('--check')) fs.writeFileSync(OUT, text);
else if (!fs.existsSync(OUT) || fs.readFileSync(OUT, 'utf8') !== text) {
	console.error('licenses.txt is out of date: run `just licenses`.');
	process.exit(1);
}
