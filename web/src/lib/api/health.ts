import type { Client } from 'openapi-fetch';
import type { paths } from './schema';

export type Health = { state: 'ok'; version: string } | { state: 'error' };

/** Asks the server for its health and version. */
export async function fetchHealth(client: Client<paths>): Promise<Health> {
	try {
		const { data } = await client.GET('/api/v1/health');
		if (data?.status === 'ok') return { state: 'ok', version: data.version };
	} catch {
		// A network error means the server does not answer.
	}
	return { state: 'error' };
}
