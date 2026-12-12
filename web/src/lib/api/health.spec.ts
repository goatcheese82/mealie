import createClient from 'openapi-fetch';
import { describe, expect, it } from 'vitest';
import { fetchHealth } from './health';
import type { paths } from './schema';

function clientReturning(response: () => Response | Promise<Response>) {
	return createClient<paths>({ baseUrl: 'http://test', fetch: async () => response() });
}

describe('fetchHealth', () => {
	it('returns the version when the server is up', async () => {
		const client = clientReturning(() => Response.json({ status: 'ok', version: '1.2.3' }));
		expect(await fetchHealth(client)).toEqual({ state: 'ok', version: '1.2.3' });
	});

	it('returns an error on 503', async () => {
		const client = clientReturning(
			() => new Response(JSON.stringify({ title: 'Service Unavailable' }), { status: 503 })
		);
		expect(await fetchHealth(client)).toEqual({ state: 'error' });
	});

	it('returns an error when the request fails', async () => {
		const client = clientReturning(() => Promise.reject(new TypeError('network')));
		expect(await fetchHealth(client)).toEqual({ state: 'error' });
	});
});
