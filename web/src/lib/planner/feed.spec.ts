import { describe, expect, it } from 'vitest';
import { defaultChoices, feedAddress, feedProblem } from './feed.js';

const url = 'https://mealie.example/api/v1/meal-plan/feeds/token/meal-plan.ics';

describe('feedAddress', () => {
	it('has no options for the default choices', () => {
		expect(feedAddress(url, defaultChoices('Europe/Berlin'))).toBe(url);
	});

	it('names the meals when some are off', () => {
		const c = defaultChoices('UTC');
		c.types.snack = false;
		c.types.drink = false;
		expect(feedAddress(url, c)).toBe(`${url}?types=breakfast%2Clunch%2Cdinner%2Cside%2Cdessert`);
	});

	it('gives the zone and the length only with a time', () => {
		const c = defaultChoices('America/New_York');
		c.length = '45';
		expect(feedAddress(url, c)).toBe(url);
		c.times.dinner = '18:30';
		expect(feedAddress(url, c)).toBe(`${url}?tz=America%2FNew_York&dinner=18%3A30&length=45`);
		c.length = '60';
		expect(feedAddress(url, c)).toBe(`${url}?tz=America%2FNew_York&dinner=18%3A30`);
	});

	it('leaves out the time of a meal that is off', () => {
		const c = defaultChoices('UTC');
		c.times.lunch = '12:00';
		c.types.lunch = false;
		expect(feedAddress(url, c)).toBe(
			`${url}?types=breakfast%2Cdinner%2Cside%2Csnack%2Cdrink%2Cdessert`
		);
	});

	it('has the other options', () => {
		const c = defaultChoices('UTC');
		c.recipesOnly = true;
		c.summary = '${title}';
		c.description = '  ';
		const address = new URL(feedAddress(url, c));
		expect(Object.fromEntries(address.searchParams)).toEqual({
			recipesOnly: 'true',
			summary: '${title}'
		});
	});
});

describe('feedProblem', () => {
	it('is undefined for good choices', () => {
		const c = defaultChoices('UTC');
		expect(feedProblem(c)).toBeUndefined();
		c.times.dinner = '18:30';
		expect(feedProblem(c)).toBeUndefined();
	});

	it('finds what is wrong', () => {
		const none = defaultChoices('UTC');
		for (const t of Object.keys(none.types)) none.types[t as keyof typeof none.types] = false;
		expect(feedProblem(none)).toBe('no-meal');

		const time = defaultChoices('UTC');
		time.times.dinner = '6pm';
		expect(feedProblem(time)).toBe('time');
		// The time of a meal that is off does not count.
		time.types.dinner = false;
		expect(feedProblem(time)).toBeUndefined();

		const zone = defaultChoices(' ');
		expect(feedProblem(zone)).toBeUndefined();
		zone.times.dinner = '18:00';
		expect(feedProblem(zone)).toBe('zone');

		for (const length of ['', '0', '1.5', '1441', 'long']) {
			const c = defaultChoices('UTC');
			c.times.lunch = '12:00';
			c.length = length;
			expect(feedProblem(c), length).toBe('length');
		}

		const text = defaultChoices('UTC');
		text.summary = 'a'.repeat(501);
		expect(feedProblem(text)).toBe('text');
	});
});
