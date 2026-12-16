import type { components } from '#lib/api/schema.js';
import { getLocale } from '#lib/paraglide/runtime.js';

/** What the form of a person sends. A new person also has a password. */
export type UserBody = components['schemas']['AdminUserBody'] & { password?: string };

const units = ['B', 'KB', 'MB', 'GB', 'TB'];

/** Writes a size in bytes in the largest unit that keeps it at 1 or more, such as "1.5 MB". */
export function formatBytes(bytes: number): string {
	let value = Math.max(0, bytes);
	let unit = 0;
	while (value >= 1024 && unit < units.length - 1) {
		value /= 1024;
		unit++;
	}
	const digits = unit === 0 || value >= 100 ? 0 : 1;
	return `${value.toLocaleString(getLocale(), { maximumFractionDigits: digits })} ${units[unit]}`;
}

/** True when the address is one that other devices can open: not localhost. */
export function isPublicBaseUrl(url: string): boolean {
	try {
		const host = new URL(url).hostname;
		return host !== 'localhost' && host !== '127.0.0.1' && host !== '[::1]';
	} catch {
		return false;
	}
}

/** The households of a group, by name. */
export function householdsOf<T extends { group: { id: string }; name: string }>(
	households: T[],
	groupId: string
): T[] {
	return households
		.filter((h) => h.group.id === groupId)
		.sort((a, b) => a.name.localeCompare(b.name));
}
