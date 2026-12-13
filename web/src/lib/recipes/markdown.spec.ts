import { describe, expect, it } from 'vitest';
import { markdownText, renderMarkdown } from './markdown.js';

describe('renderMarkdown', () => {
	it('renders formatting and line breaks', () => {
		expect(renderMarkdown('Cook the **onions**.\nStir.')).toBe(
			'<p>Cook the <strong>onions</strong>.<br>\nStir.</p>\n'
		);
	});
	it('escapes HTML', () => {
		const html = renderMarkdown('<script>alert(1)</script> <img src=x onerror=alert(1)>');
		expect(html).not.toContain('<script');
		expect(html).not.toContain('<img');
	});
	it('refuses script links and opens the others in a new tab', () => {
		expect(renderMarkdown('[x](javascript:alert(1))')).not.toContain('href');
		expect(renderMarkdown('[x](https://example.com)')).toContain(
			'<a href="https://example.com" target="_blank" rel="noopener noreferrer">'
		);
	});
});

describe('markdownText', () => {
	it('removes the formatting and keeps the words', () => {
		expect(markdownText('A **warm** bowl,\n[for you](https://example.com) & <me>.')).toBe(
			'A warm bowl, for you & <me>.'
		);
	});
});
