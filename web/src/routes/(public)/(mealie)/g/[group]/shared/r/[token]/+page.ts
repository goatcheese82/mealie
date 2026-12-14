import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import type { PageLoad } from './$types';

// The address that Mealie gave its share links. The import keeps the
// links, so an address that a person gave away works on. This route is
// not under the layout of the public pages of a group: a share link of a
// group without public pages works too.
export const load: PageLoad = ({ params }) => {
	redirect(308, resolve('/(public)/shared/[token]', { token: params.token }));
};
