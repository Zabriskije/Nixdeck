import { describe, expect, it } from 'vitest';
import { because, sentence } from './errors.ts';

describe('because', () => {
	it('says what did not work and why, ended once', () => {
		expect(because('Could not restart `caddy`', 'systemd refused. Check its logs')).toBe(
			'Could not restart `caddy`: systemd refused. Check its logs.'
		);
		expect(because('Not sent', 'refused.')).toBe('Not sent: refused.');
	});

	it('leaves advice alone a sentence of its own', () => {
		expect(because('Could not save it', 'Check `journalctl -u sysdeck`')).toBe(
			'Could not save it. Check `journalctl -u sysdeck`.'
		);
	});
});

describe('sentence', () => {
	it('starts with a capital and ends with a period', () => {
		expect(sentence('a password is already set')).toBe('A password is already set.');
		expect(sentence('`a.nix` is gone.')).toBe('`a.nix` is gone.');
	});
});
