import { api } from '#lib/api/client.js';
import { NO_AI, type ImportOptions } from './import.js';

/** Asks the server which imports it can do with an AI model. A server that does not answer has none. */
export async function loadImportOptions(): Promise<ImportOptions> {
	const result = await api.GET('/api/v1/recipes/import/options').catch(() => undefined);
	return result?.data ?? NO_AI;
}
