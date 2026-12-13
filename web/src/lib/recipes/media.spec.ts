import { describe, expect, it } from 'vitest';
import { fileSize } from './media';

describe('fileSize', () => {
	it('picks a unit that people read easily', () => {
		expect(fileSize(0, 'en-US')).toBe('0 byte');
		expect(fileSize(999, 'en-US')).toBe('999 byte');
		expect(fileSize(340_400, 'en-US')).toBe('340 kB');
		expect(fileSize(1_240_000, 'en-US')).toBe('1.2 MB');
		expect(fileSize(50_000_000, 'en-US')).toBe('50 MB');
	});

	it('follows the language', () => {
		expect(fileSize(1_240_000, 'de-DE')).toBe('1,2 MB');
	});
});
