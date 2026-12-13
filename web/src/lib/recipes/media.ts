import { api } from '#lib/api/client.js';
import { problemMessage } from '#lib/api/problem.js';
import type { components } from '#lib/api/schema.js';
import { m } from '#lib/paraglide/messages.js';

export type RecipeAsset = components['schemas']['RecipeAssetOut'];

/** The largest uploads the server reads. */
export const MAX_IMAGE_BYTES = 20 * 1024 * 1024;
export const MAX_ASSET_BYTES = 50 * 1024 * 1024;

/** What the editor will do to the recipe's image on save. */
export type ImageChange = {
	/** A new image to upload. */
	file: File | null;
	/** True to remove the image the recipe has. */
	remove: boolean;
};

export function noImageChange(): ImageChange {
	return { file: null, remove: false };
}

/** Builds the multipart form that the upload endpoints read. */
function form(file: File, name = ''): FormData {
	const data = new FormData();
	data.append('file', file);
	if (name.trim()) data.append('name', name.trim());
	return data;
}

/**
 * Uploads or removes the recipe's image as the editor asked. Returns ""
 * when it worked or when there was nothing to do, and else a sentence for
 * the user.
 */
export async function applyImageChange(id: string, change: ImageChange): Promise<string> {
	const params = { path: { id } };
	try {
		if (change.file) {
			if (change.file.size > MAX_IMAGE_BYTES) return m.recipe_image_too_big();
			const file = change.file;
			const { response, error } = await api.PUT('/api/v1/recipes/{id}/image', {
				params,
				// The generated type names the file as text. The serializer sends the form.
				body: { file: file.name },
				bodySerializer: () => form(file)
			});
			return response.ok ? '' : problemMessage(error, m.upload_failed());
		}
		if (change.remove) {
			const { response, error } = await api.DELETE('/api/v1/recipes/{id}/image', { params });
			return response.ok ? '' : problemMessage(error, m.error_generic());
		}
		return '';
	} catch {
		// The connection broke, for example because the file was too large.
		return m.upload_failed();
	}
}

/** Attaches a file to a recipe. Returns the new asset, or a sentence for the user. */
export async function attachFile(
	id: string,
	file: File,
	name: string
): Promise<{ asset: RecipeAsset } | { error: string }> {
	if (file.size > MAX_ASSET_BYTES) return { error: m.recipe_file_too_big() };
	try {
		const { data, error } = await api.POST('/api/v1/recipes/{id}/assets', {
			params: { path: { id } },
			body: { file: file.name },
			bodySerializer: () => form(file, name)
		});
		return data ? { asset: data } : { error: problemMessage(error, m.upload_failed()) };
	} catch {
		return { error: m.upload_failed() };
	}
}

/** Removes a file from a recipe. Returns false when it fails. */
export async function removeAsset(id: string, assetId: string): Promise<boolean> {
	const { response } = await api.DELETE('/api/v1/recipes/{id}/assets/{assetId}', {
		params: { path: { id, assetId } }
	});
	return response.ok;
}

/** A file size for people: "340 kB", "1.2 MB". */
export function fileSize(bytes: number, locale: string): string {
	const [amount, unit] =
		bytes < 1000
			? [bytes, 'byte']
			: bytes < 1_000_000
				? [bytes / 1000, 'kilobyte']
				: [bytes / 1_000_000, 'megabyte'];
	return new Intl.NumberFormat(locale, {
		style: 'unit',
		unit,
		unitDisplay: 'short',
		maximumFractionDigits: unit === 'megabyte' ? 1 : 0
	}).format(amount);
}
