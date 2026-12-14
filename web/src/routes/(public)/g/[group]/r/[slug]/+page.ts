import { error } from '@sveltejs/kit';
import { api } from '#lib/api/client.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	const { data, response } = await api.GET('/api/v1/public/groups/{group}/recipes/{slug}', {
		params: { path: { group: params.group, slug: params.slug } },
		fetch
	});
	if (!data) error(response.status === 404 ? 404 : 500);
	return { recipe: data };
};
