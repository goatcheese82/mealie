import type { components } from '#lib/api/schema.js';

export type RecipeImport = components['schemas']['RecipeImportOut'];
export type ImportWarning = RecipeImport['warnings'][number];

export type ImportBatch = components['schemas']['RecipeImportBatchOut'];
export type ImportBatchSummary = components['schemas']['RecipeImportBatchSummaryOut'];
export type ImportItem = components['schemas']['RecipeImportItemOut'];
export type ImportError = NonNullable<ImportItem['error']>;

/** Where the recipe to import is. */
export type ImportMode = 'url' | 'bulk' | 'text' | 'file';

/** The choices that the import page keeps between visits. */
export type ImportChoices = { importTags: boolean; importCategories: boolean };

/** Where the browser keeps the choices. */
export const IMPORT_KEY = 'mealie.import.v1';

/** The largest pasted text, in bytes. It is the limit of the server. */
export const MAX_TEXT_BYTES = 10 * 1024 * 1024;

/** The largest recipe file. It is the limit of the server. */
export const MAX_FILE_BYTES = 256 * 1024 * 1024;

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

/** The most addresses in one import of several pages. It is the limit of the server. */
export const MAX_BULK_URLS = 200;

/** Where the browser keeps the addresses to try again, until the import page reads them. */
export const RETRY_KEY = 'mealie.import.retry.v1';

/** The lines of the text that have something in them. Each one is an address to import. */
export function bulkLines(text: string): string[] {
	return text
		.split(/\r?\n/)
		.map((line) => line.trim())
		.filter((line) => line !== '');
}

/** The number of addresses of a batch that need no more work. */
export function settled(batch: Pick<ImportBatchSummary, 'done' | 'failed'>): number {
	return batch.done + batch.failed;
}

/**
 * The addresses of a batch that are worth a second try, one on each line.
 * A line that is not a web address stays out, because it fails again.
 */
export function retryText(batch: Pick<ImportBatch, 'items'>): string {
	return batch.items
		.filter((item) => item.status === 'failed' && item.error !== 'bad_url')
		.map((item) => item.url)
		.join('\n');
}

/** Reads a batch from the data of a server event. Undefined when the data is not a batch. */
export function parseBatchEvent(data: unknown): ImportBatch | undefined {
	if (typeof data !== 'string') return undefined;
	let value: unknown;
	try {
		value = JSON.parse(data);
	} catch {
		return undefined;
	}
	if (typeof value !== 'object' || value === null) return undefined;
	const batch = value as Partial<ImportBatch>;
	if (typeof batch.id !== 'string' || !Array.isArray(batch.items)) return undefined;
	return batch as ImportBatch;
}
