import { describe, expect, it } from 'vitest';
import { convertible } from './compose.ts';

describe('convertible', () => {
	it('finds `services:` at the top level', () => {
		expect(convertible('services:\n  web:\n    image: nginx\n')).toBe(true);
		expect(convertible('name: app\nservices :\n  web: {}\n')).toBe(true);
	});

	it('finds a `docker run` as a guide gives it', () => {
		expect(convertible('docker run -d nginx')).toBe(true);
		expect(convertible('# first\n$ sudo podman container create \\\n  nginx')).toBe(true);
	});

	it('leaves Nix and nested keys alone', () => {
		expect(convertible('{ ... }:\n{\n  services.nixdeck.enable = true;\n}\n')).toBe(false);
		expect(convertible('x:\n  services:\n')).toBe(false);
		expect(convertible('# see docker run docs\n{ }')).toBe(false);
		expect(convertible('docker runner')).toBe(false);
		expect(convertible(undefined)).toBe(false);
	});
});
