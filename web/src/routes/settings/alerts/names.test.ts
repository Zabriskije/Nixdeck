import { describe, expect, it } from 'vitest';
import type { AlertService } from '#lib/api.ts';
import { defaultName } from './names.ts';

const service = (id: string, label: string): AlertService => ({ id, label, fields: [] });

describe('defaultName', () => {
	it('is the service, numbered when taken', () => {
		expect(defaultName(service('telegram', 'Telegram'), {}, [])).toBe('Telegram');
		expect(defaultName(service('telegram', 'Telegram'), {}, ['telegram', 'Telegram 2'])).toBe(
			'Telegram 3'
		);
	});

	it('is where a webhook goes, or the scheme of a custom URL, capitalized', () => {
		expect(defaultName(service('generic', 'Generic'), { url: 'https://n8n.lan/hook' }, [])).toBe(
			'n8n.lan'
		);
		expect(defaultName(service('generic', 'Generic'), { url: 'not a url' }, [])).toBe('Generic');
		expect(defaultName(service('custom', 'Custom'), { url: 'pushover://x@y/' }, [])).toBe(
			'Pushover'
		);
		expect(defaultName(service('custom', 'Custom'), {}, [])).toBe('Custom');
	});
});
