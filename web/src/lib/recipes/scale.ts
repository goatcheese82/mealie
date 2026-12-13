/**
 * Returns the next scale of a recipe when the cook presses more (+1) or
 * less (-1). A recipe with servings moves one serving at a time. A recipe
 * without servings moves half a batch at a time.
 */
export function stepScale(scale: number, servings: number, direction: 1 | -1): number {
	if (servings > 0) {
		const target = Math.max(1, Math.round(scale * servings) + direction);
		return target / servings;
	}
	return Math.max(0.5, Math.round(scale * 2 + direction) / 2);
}
