import { error } from '@sveltejs/kit';
import { api } from '#lib/api/client.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	const { data, response } = await api.GET('/api/v1/shared/{token}', {
		params: { path: { token: params.token } },
		fetch
	});
	// 422: the address has a token that is too long to be one.
	if (!data) error([404, 422].includes(response.status) ? 404 : 500);
	return { shared: data };
};
