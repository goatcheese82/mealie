import { error } from '@sveltejs/kit';
import { api } from '#lib/api/client.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	const { data, response } = await api.GET('/api/v1/recipes/import/batches/{id}', {
		params: { path: { id: params.id } },
		fetch
	});
	// An id that is not a UUID gets 422. For the person it is a page that does not exist.
	if (!data) error(response.status === 404 || response.status === 422 ? 404 : 500);
	return { batch: data };
};
