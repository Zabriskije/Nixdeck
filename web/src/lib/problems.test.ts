import { describe, expect, it } from 'vitest';
import { channelToasts, fileToasts } from './problems.ts';

const texts = (list: { text: string }[]) => list.map((t) => t.text);

describe('fileToasts', () => {
	it('says where, why and what holds meanwhile', () => {
		const problem = { line: 12, text: 'unknown setting `images.onn`' };
		expect(texts(fileToasts({ version: 1, problem }))).toEqual([
			'`settings.yaml`, line 12: unknown setting `images.onn`. Using the last valid settings.'
		]);
		expect(
			texts(fileToasts({ version: 0, defaults: true, problem: { text: 'it could not be read' } }))
		).toEqual(['`settings.yaml`: it could not be read. Using the defaults.']);
	});

	it('says nothing of a valid file', () => {
		expect(fileToasts(null)).toEqual([]);
		expect(fileToasts({ version: 0 })).toEqual([]);
	});
});

describe('channelToasts', () => {
	it('has one for each channel', () => {
		const channels = [{ channel: 'Bot', text: 'could not read its `tokenFile`: it is empty' }];
		expect(texts(channelToasts({ version: 0, channels }))).toEqual([
			'`Bot` cannot send alerts: could not read its `tokenFile`: it is empty.'
		]);
	});
});
