import { error } from '@sveltejs/kit';
import { api } from '#lib/api/client.js';
import type { LayoutLoad } from './$types';

// The recipe page and its edit page share one load of the recipe.
export const load: LayoutLoad = async ({ fetch, params }) => {
	const { data, response } = await api.GET('/api/v1/recipes/slug/{slug}', {
		params: { path: { slug: params.slug } },
		fetch
	});
	if (!data) error(response.status === 404 ? 404 : 500);
	return { recipe: data };
};
