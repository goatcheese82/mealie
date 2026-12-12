/** Returns the list with the item at `index` moved by `by` places. */
export function moved<T>(list: T[], index: number, by: number): T[] {
	const to = index + by;
	if (to < 0 || to >= list.length) return list;
	const out = [...list];
	const [item] = out.splice(index, 1);
	out.splice(to, 0, item);
	return out;
}
