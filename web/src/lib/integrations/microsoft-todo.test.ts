import { describe, expect, it } from 'vitest';
import { connectErrorText, freeTodoLists, linkProblemText } from './microsoft-todo.js';

describe('connectErrorText', () => {
	it('has no text without an error', () => {
		expect(connectErrorText(null)).toBe('');
		expect(connectErrorText('')).toBe('');
	});
	it('has a text of its own for each reason', () => {
		const codes = ['session', 'state', 'denied', 'refused', 'unreachable', 'failed'];
		const texts = codes.map(connectErrorText);
		expect(new Set(texts).size).toBe(codes.length);
		for (const text of texts) expect(text).not.toBe('');
	});
	it('takes a reason that it does not know as a failure', () => {
		expect(connectErrorText('new_reason')).toBe(connectErrorText('failed'));
	});
});

describe('linkProblemText', () => {
	it('has no text for a link that works', () => {
		expect(linkProblemText({ problem: '', detail: '' })).toBe('');
	});
	it('says that the list is gone', () => {
		expect(linkProblemText({ problem: 'list_gone', detail: '' })).toContain('no longer');
	});
	it('adds the detail of a failed check', () => {
		expect(linkProblemText({ problem: 'failed', detail: 'Microsoft did not answer.' })).toMatch(
			/tries again\. Microsoft did not answer\.$/
		);
		expect(linkProblemText({ problem: 'failed', detail: '' })).toMatch(/tries again\.$/);
	});
});

describe('freeTodoLists', () => {
	it('leaves out the lists that have a link', () => {
		const list = (id: string, linked: boolean) => ({
			id,
			name: id,
			linked,
			default: false,
			shared: false
		});
		expect(
			freeTodoLists([list('a', false), list('b', true), list('c', false)]).map((l) => l.id)
		).toEqual(['a', 'c']);
	});
});
