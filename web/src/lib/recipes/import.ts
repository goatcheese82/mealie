import type { components } from '#lib/api/schema.js';

export type RecipeImport = components['schemas']['RecipeImportOut'];
export type ImportWarning = RecipeImport['warnings'][number];

export type ImportBatch = components['schemas']['RecipeImportBatchOut'];
export type ImportBatchSummary = components['schemas']['RecipeImportBatchSummaryOut'];
export type ImportItem = components['schemas']['RecipeImportItemOut'];
export type ImportError = NonNullable<ImportItem['error']>;
/** What to know about an item of a batch that is done. */
export type ItemWarning = ImportItem['warnings'][number];
/** Which imports the server can do with an AI model. */
export type ImportOptions = components['schemas']['RecipeImportOptionsOut'];

/** Where the recipe to import is. */
export type ImportMode = 'url' | 'bulk' | 'text' | 'file' | 'app' | 'photo' | 'document' | 'video';

/** The modes that need an AI model on the server. */
export const AI_MODES: readonly ImportMode[] = ['photo', 'document', 'video'];

/** The options of a server without an AI model. */
export const NO_AI: ImportOptions = {
	aiPages: false,
	photos: false,
	maxPhotos: 10,
	documents: [],
	videos: false,
	videoSpeech: false
};

/** The modes that the import page offers on a server with these options. */
export function availableModes(options: ImportOptions): ImportMode[] {
	const modes: ImportMode[] = ['url', 'bulk', 'text', 'file', 'app'];
	if (options.photos) modes.push('photo');
	if (options.documents.length > 0) modes.push('document');
	if (options.videos) modes.push('video');
	return modes;
}

/** The value of the accept attribute for the documents that the server reads. */
export function documentAccept(options: Pick<ImportOptions, 'documents'>): string {
	return options.documents.map((ext) => '.' + ext).join(',');
}

/** The largest photo. It is the limit of the server. */
export const MAX_PHOTO_BYTES = 20 * 1024 * 1024;

/** The largest document. It is the limit of the server. */
export const MAX_DOCUMENT_BYTES = 50 * 1024 * 1024;

/** An app whose export files the server reads. */
export type ImportApp = Exclude<ImportBatchSummary['source'], ''>;

/** The apps, with their names and the files that the file field offers. */
export const IMPORT_APPS: readonly { app: ImportApp; name: string; accept: string }[] = [
	{ app: 'chowdown', name: 'Chowdown', accept: '.zip' },
	{ app: 'cookn', name: "Cook'n", accept: '.zip' },
	{ app: 'copymethat', name: 'Copy Me That', accept: '.zip' },
	{ app: 'myrecipebox', name: 'My Recipe Box', accept: '.csv,.txt' },
	{ app: 'nextcloud', name: 'Nextcloud Cookbook', accept: '.zip' },
	{ app: 'paprika', name: 'Paprika', accept: '.paprikarecipes,.paprikarecipe,.zip' },
	{ app: 'plantoeat', name: 'Plan to Eat', accept: '.csv,.txt,.zip' },
	{ app: 'recipekeeper', name: 'Recipe Keeper', accept: '.zip' },
	{ app: 'tandoor', name: 'Tandoor Recipes', accept: '.zip' }
];

/** The name of an app, or the text when it is not one. */
export function appName(app: string): string {
	return IMPORT_APPS.find((a) => a.app === app)?.name ?? app;
}

/** Reads an app from text, such as a stored choice. Paprika when the text is not an app. */
export function parseApp(text: string | null | undefined): ImportApp {
	return IMPORT_APPS.find((a) => a.app === text)?.app ?? 'paprika';
}

/** The largest export file of an app. It is the limit of the server. */
export const MAX_APP_BYTES = 4 * 1024 * 1024 * 1024;

/** What an item of a batch is: its address, or the names of its files. */
export function itemSource(item: Pick<ImportItem, 'kind' | 'url' | 'files'>): string {
	return item.kind === 'images' || item.kind === 'document' ? item.files.join(', ') : item.url;
}

/** The choices that the import page keeps between visits. */
export type ImportChoices = { importTags: boolean; importCategories: boolean; useAI: boolean };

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
	return {
		importTags: s.importTags === true,
		importCategories: s.importCategories === true,
		useAI: s.useAI === true
	};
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
 * The web pages of a batch that are worth a second try, one address on
 * each line. A line that is not a web address stays out, because it fails
 * again. Videos and files stay out too: the import page starts them one at a time.
 */
export function retryText(batch: Pick<ImportBatch, 'items'>): string {
	return batch.items
		.filter((item) => item.kind === 'url' && item.status === 'failed' && item.error !== 'bad_url')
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
