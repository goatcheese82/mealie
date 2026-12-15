/** The parts of a recipe that the address of a "link" action can have. */
export type ActionRecipe = {
	id: string;
	slug: string;
	servings: number;
	yieldQuantity: number;
	yieldText: string;
};

/** The fields that a person can write in the address of a "link" action. */
export const ACTION_FIELDS = [
	'${url}',
	'${id}',
	'${slug}',
	'${servings}',
	'${yieldQuantity}',
	'${yieldText}'
] as const;

/** An example of the field that becomes the address of a new share link. */
export const SHARE_LINK_FIELD = '${share-link-expires-seconds-86400}';

const shareLinkField = /\$\{share-link-expires-seconds-(\d+)\}/g;
const DAY = 86400;
/** The longest time of a share link, in days. */
const MAX_DAYS = 365;

/**
 * The share link fields of an address, each one time, with the days that
 * its link works. A share link works for whole days, so the seconds of the
 * field go up to the next day.
 */
export function shareLinkFields(url: string): { field: string; days: number }[] {
	const fields = new Map<string, number>();
	for (const match of url.matchAll(shareLinkField)) {
		const seconds = Number(match[1]);
		if (seconds > 0) fields.set(match[0], Math.min(MAX_DAYS, Math.ceil(seconds / DAY)));
	}
	return Array.from(fields, ([field, days]) => ({ field, days }));
}

/** A number as the address shows it: 1.5, not 1.5000000000000002. */
const numberText = (n: number) => String(Math.round(n * 1000) / 1000);

/**
 * Puts the parts of a recipe in the address of a "link" action. Each value
 * is encoded, so a value with "&" or "#" stays one value of the address.
 * A recipe without servings counts as 1, as in the scale of the recipe page.
 *
 * shareLinks has the address of the share link for each share link field.
 */
export function fillActionUrl(
	url: string,
	recipe: ActionRecipe,
	scale: number,
	pageUrl: string,
	shareLinks: Record<string, string> = {}
): string {
	const values: Record<string, string> = {
		'${url}': pageUrl,
		'${id}': recipe.id,
		'${slug}': recipe.slug,
		'${servings}': numberText((recipe.servings || 1) * scale),
		'${yieldQuantity}': numberText((recipe.yieldQuantity || 1) * scale),
		'${yieldText}': recipe.yieldText,
		...shareLinks
	};
	let out = url;
	for (const [field, value] of Object.entries(values)) {
		out = out.replaceAll(field, encodeURIComponent(value));
	}
	return out;
}

/** True for an address that a browser opens as a page: http or https. */
export function isWebAddress(url: string): boolean {
	try {
		const u = new URL(url);
		return u.protocol === 'http:' || u.protocol === 'https:';
	} catch {
		return false;
	}
}
