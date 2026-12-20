import { describe, expect, it } from 'vitest';
import { isCompose } from './compose.ts';

describe('isCompose', () => {
	it('finds `services:` at the top level', () => {
		expect(isCompose('services:\n  web:\n    image: nginx\n')).toBe(true);
		expect(isCompose('name: app\nservices :\n  web: {}\n')).toBe(true);
	});

	it('leaves Nix and nested keys alone', () => {
		expect(isCompose('{ ... }:\n{\n  services.sysdeck.enable = true;\n}\n')).toBe(false);
		expect(isCompose('x:\n  services:\n')).toBe(false);
		expect(isCompose(undefined)).toBe(false);
	});
});
