import { describe, expect, it } from 'vitest';
import { fillActionUrl, isWebAddress, shareLinkFields } from './action-url.js';

const soup = {
	id: 'r1',
	slug: 'tomato-soup',
	servings: 4,
	yieldQuantity: 0,
	yieldText: 'big bowls'
};

describe('fillActionUrl', () => {
	it('puts the parts of the recipe in the address', () => {
		expect(
			fillActionUrl(
				'https://shop.example/add?u=${url}&id=${id}&s=${slug}&n=${servings}&q=${yieldQuantity}&t=${yieldText}',
				soup,
				1.5,
				'https://mealie.example/recipe/tomato-soup?a=1&b=2'
			)
		).toBe(
			'https://shop.example/add?u=https%3A%2F%2Fmealie.example%2Frecipe%2Ftomato-soup%3Fa%3D1%26b%3D2&id=r1&s=tomato-soup&n=6&q=1.5&t=big%20bowls'
		);
	});

	it('fills a field each time it is there', () => {
		expect(fillActionUrl('https://x.example/${slug}/${slug}', soup, 1, '')).toBe(
			'https://x.example/tomato-soup/tomato-soup'
		);
	});

	it('counts a recipe without servings as 1', () => {
		expect(fillActionUrl('https://x.example/?n=${servings}', { ...soup, servings: 0 }, 3, '')).toBe(
			'https://x.example/?n=3'
		);
	});

	it('shows no long tail for a scaled number', () => {
		expect(
			fillActionUrl('https://x.example/?n=${servings}', { ...soup, servings: 1 }, 0.1 + 0.2, '')
		).toBe('https://x.example/?n=0.3');
	});

	it('leaves other text with a dollar as it is', () => {
		expect(fillActionUrl('https://x.example/?price=${price}&a=$1', soup, 1, '')).toBe(
			'https://x.example/?price=${price}&a=$1'
		);
	});

	it('puts in the share links', () => {
		const url = 'https://x.example/?l=${share-link-expires-seconds-600}&id=${id}';
		expect(
			fillActionUrl(url, soup, 1, '', {
				'${share-link-expires-seconds-600}': 'https://mealie.example/shared/abc'
			})
		).toBe('https://x.example/?l=https%3A%2F%2Fmealie.example%2Fshared%2Fabc&id=r1');
	});
});

describe('shareLinkFields', () => {
	it('finds each field one time, with whole days', () => {
		expect(
			shareLinkFields(
				'https://x.example/?a=${share-link-expires-seconds-600}&b=${share-link-expires-seconds-600}&c=${share-link-expires-seconds-86401}'
			)
		).toEqual([
			{ field: '${share-link-expires-seconds-600}', days: 1 },
			{ field: '${share-link-expires-seconds-86401}', days: 2 }
		]);
	});

	it('gives a link a year at the most', () => {
		expect(
			shareLinkFields('https://x.example/?a=${share-link-expires-seconds-99999999999}')
		).toEqual([{ field: '${share-link-expires-seconds-99999999999}', days: 365 }]);
	});

	it('leaves out a field with 0 seconds and other fields', () => {
		expect(
			shareLinkFields(
				'https://x.example/?a=${share-link-expires-seconds-0}&b=${slug}&c=${share-link}'
			)
		).toEqual([]);
	});
});

describe('isWebAddress', () => {
	it('takes http and https only', () => {
		expect(isWebAddress('https://x.example/?a=${slug}')).toBe(true);
		expect(isWebAddress('http://x.example')).toBe(true);
		expect(isWebAddress('javascript:alert(1)')).toBe(false);
		expect(isWebAddress('data:text/html,x')).toBe(false);
		expect(isWebAddress('x.example')).toBe(false);
		expect(isWebAddress('')).toBe(false);
	});
});
