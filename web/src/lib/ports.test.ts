import { describe, expect, it } from 'vitest';
import { shownPorts } from './ports.ts';

describe('shownPorts', () => {
	it('shows each number once, lowest first, a link where it takes TCP', () => {
		expect(
			shownPorts(
				[
					[
						{ port: 8080, proto: 'tcp' },
						{ port: 443, proto: 'udp' }
					],
					[{ port: 443, proto: 'tcp' }],
					undefined,
					[{ port: 53, proto: 'udp' }]
				],
				'nixos.lan'
			)
		).toEqual([
			{ port: 53, label: '53/udp' },
			{ port: 443, label: '443', href: 'https://nixos.lan:443' },
			{ port: 8080, label: '8080', href: 'http://nixos.lan:8080' }
		]);
	});
});
