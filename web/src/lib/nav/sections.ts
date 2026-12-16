/** A page in a menu of the top bar. */
export type NavLink = { href: string; label: () => string };

/** A group of pages in the top bar. With one link it shows as a plain link. */
export type NavSection = {
	id: string;
	label: () => string;
	links: NavLink[];
	/** Other paths that belong to the section, such as `/recipe/` for Recipes. */
	prefixes?: string[];
};

const under = (pathname: string, href: string) =>
	pathname === href || pathname.startsWith(href.endsWith('/') ? href : href + '/');

/**
 * Finds the link of the page at `pathname`: the link with the longest address that the
 * path is on or under. So `/admin/users/7` is on People, not on Server (`/admin`).
 */
export function currentLink(pathname: string, links: NavLink[]): NavLink | undefined {
	let best: NavLink | undefined;
	for (const link of links) {
		if (under(pathname, link.href) && (!best || link.href.length > best.href.length)) best = link;
	}
	return best;
}

/** Finds the section of the page at `pathname`, by its links and its other paths. */
export function currentSection(pathname: string, sections: NavSection[]): NavSection | undefined {
	let best: NavSection | undefined;
	let length = 0;
	for (const section of sections) {
		const paths = [...section.links.map((link) => link.href), ...(section.prefixes ?? [])];
		for (const path of paths) {
			if (under(pathname, path) && path.length > length) {
				best = section;
				length = path.length;
			}
		}
	}
	return best;
}
