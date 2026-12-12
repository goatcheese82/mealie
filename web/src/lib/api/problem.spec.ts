import { describe, expect, it } from 'vitest';
import { problemMessage } from './problem';

describe('problemMessage', () => {
	it('prefers the detail', () => {
		expect(problemMessage({ detail: 'That email is already in use.' }, 'x')).toBe(
			'That email is already in use.'
		);
	});

	it('names the field of a validation error', () => {
		expect(
			problemMessage(
				{
					detail: 'validation failed',
					errors: [{ message: 'expected length >= 8', location: 'body.password' }]
				},
				'x'
			)
		).toBe('password: expected length >= 8');
	});

	it('falls back when there is no body', () => {
		expect(problemMessage(undefined, 'Something went wrong.')).toBe('Something went wrong.');
	});
});
