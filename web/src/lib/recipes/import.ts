import type { components } from '#lib/api/schema.js';

export type RecipeImport = components['schemas']['RecipeImportOut'];
export type ImportWarning = RecipeImport['warnings'][number];

/** Where the recipe to import is. */
export type ImportMode = 'url' | 'text';

/** The choices that the import page keeps between visits. */
export type ImportChoices = { importTags: boolean; importCategories: boolean };

/** Where the browser keeps the choices. */
export const IMPORT_KEY = 'mealie.import.v1';

/** The largest pasted text, in bytes. It is the limit of the server. */
export const MAX_TEXT_BYTES = 10 * 1024 * 1024;

/** Reads the stored choices. Anything that it cannot read is off. */
export function parseImportChoices(text: string | null): ImportChoices {
	let stored: unknown;
	try {
		stored = JSON.parse(text ?? 'null');
	} catch {
		stored = null;
	}
	const s = (typeof stored === 'object' && stored !== null ? stored : {}) as Record<
		string,
		unknown
	>;
	return { importTags: s.importTags === true, importCategories: s.importCategories === true };
}

/**
 * The address to start the page with, from the page's own address. A link
 * such as /recipes/import?url=https://site/recipe fills the form, so a
 * bookmark or a phone's share sheet can open the import page.
 */
export function startURL(params: Pick<URLSearchParams, 'get'>): string {
	const value = (params.get('url') ?? '').trim();
	return value.length <= 4096 ? value : '';
}

/** True when the text is larger than the server accepts. */
export function tooBig(text: string): boolean {
	// A character is at most 4 bytes, so a short text needs no count.
	return text.length * 4 > MAX_TEXT_BYTES && new Blob([text]).size > MAX_TEXT_BYTES;
}
