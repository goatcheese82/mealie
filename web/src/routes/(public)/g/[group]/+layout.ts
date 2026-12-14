import { error } from '@sveltejs/kit';
import { api } from '#lib/api/client.js';
import type { LayoutLoad } from './$types';

// The public pages of a group share one load of the group. A group without
// public pages gives 404, the same as a group that does not exist.
export const load: LayoutLoad = async ({ fetch, params }) => {
	const { data, response } = await api.GET('/api/v1/public/groups/{group}', {
		params: { path: { group: params.group } },
		fetch
	});
	if (!data) error(response.status === 404 ? 404 : 500);
	return { group: data };
};
