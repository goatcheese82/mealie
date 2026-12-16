import { describe, expect, it } from 'vitest';
import { currentLink, currentSection, type NavSection } from './sections.js';

const label = () => '';
const sections: NavSection[] = [
	{
		id: 'recipes',
		label,
		links: [
			{ href: '/recipes', label },
			{ href: '/recipes/finder', label },
			{ href: '/cookbooks', label },
			{ href: '/timeline', label }
		],
		prefixes: ['/recipe/']
	},
	{ id: 'shopping', label, links: [{ href: '/shopping', label }] },
	{
		id: 'admin',
		label,
		links: [
			{ href: '/admin', label },
			{ href: '/admin/users', label }
		]
	}
];

describe('currentSection', () => {
	it('finds the section of a page in a menu', () => {
		expect(currentSection('/cookbooks', sections)?.id).toBe('recipes');
		expect(currentSection('/admin/users', sections)?.id).toBe('admin');
	});

	it('finds the section of a page under a link', () => {
		expect(currentSection('/shopping/0193', sections)?.id).toBe('shopping');
	});

	it('uses the other paths of a section', () => {
		expect(currentSection('/recipe/tomato-soup/edit', sections)?.id).toBe('recipes');
	});

	it('finds no section for the home page or an unknown page', () => {
		expect(currentSection('/', sections)).toBeUndefined();
		expect(currentSection('/profile', sections)).toBeUndefined();
	});

	it('does not match a path that only starts with the same letters', () => {
		expect(currentSection('/recipes-old', sections)).toBeUndefined();
	});
});

describe('currentLink', () => {
	const admin = sections[2].links;
	const recipes = sections[0].links;

	it('prefers the longest address', () => {
		expect(currentLink('/admin/users/7', admin)?.href).toBe('/admin/users');
		expect(currentLink('/recipes/finder', recipes)?.href).toBe('/recipes/finder');
	});

	it('finds the first page of a section on its own address', () => {
		expect(currentLink('/admin', admin)?.href).toBe('/admin');
	});

	it('finds no link on a page that the menu does not list', () => {
		expect(currentLink('/recipe/tomato-soup', recipes)).toBeUndefined();
	});
});
