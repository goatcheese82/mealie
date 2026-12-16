import { api } from '#lib/api/client.js';
import { problemMessage } from '#lib/api/problem.js';
import { m } from '#lib/paraglide/messages.js';
import { session } from './session.svelte.js';

/** The largest picture the server reads. */
export const MAX_PICTURE_BYTES = 20 * 1024 * 1024;

/** The kinds of file that the picture field offers. */
export const PICTURE_TYPES =
	'image/jpeg,image/png,image/webp,image/gif,image/tiff,image/heic,image/heif,image/avif,.heic,.heif,.avif';

/**
 * Uploads the picture of the signed-in user and updates the session.
 * Returns "" when it worked, and else a sentence for the user.
 */
export async function uploadPicture(file: File): Promise<string> {
	if (file.size > MAX_PICTURE_BYTES) return m.picture_too_big();
	try {
		const { data, error } = await api.PUT('/api/v1/me/image', {
			// The generated type names the file as text. The serializer sends the form.
			body: { file: file.name },
			bodySerializer: () => {
				const form = new FormData();
				form.append('file', file);
				return form;
			}
		});
		if (!data) return problemMessage(error, m.upload_failed());
		session.user = data;
		return '';
	} catch {
		// The connection broke, for example because the file was too large.
		return m.upload_failed();
	}
}

/**
 * Removes the picture of the signed-in user and updates the session.
 * Returns "" when it worked, and else a sentence for the user.
 */
export async function removePicture(): Promise<string> {
	const { response, error } = await api.DELETE('/api/v1/me/image');
	if (!response.ok) return problemMessage(error, m.error_generic());
	if (session.user) session.user = { ...session.user, image: undefined };
	return '';
}
