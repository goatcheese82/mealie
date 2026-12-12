import type { User } from '#lib/auth/session.svelte.js';

/** True when the user may edit tags, categories, tools, labels, foods and units. */
export function canOrganize(user: User): boolean {
	return user.permissions.admin || user.permissions.organize;
}

/** Splits "a, b ,, c" into ["a", "b", "c"]. */
export function splitList(text: string): string[] {
	return text
		.split(',')
		.map((s) => s.trim())
		.filter((s) => s !== '');
}
