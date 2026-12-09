// Client-side photo preparation: decode (incl. HEIC on iOS via the browser's decoder), downscale to a
// ≤2560px long edge, and re-encode as JPEG (q≈0.85). This also strips EXIF metadata.
import { api } from '#lib/api/client.js';
import type { Photo, PhotoKind } from '#lib/api/types.js';

export const MAX_EDGE = 2560;
export const MAX_BYTES = 15 * 1024 * 1024;

async function decode(file: Blob): Promise<ImageBitmap | HTMLImageElement> {
	if ('createImageBitmap' in window) {
		try {
			return await createImageBitmap(file, { imageOrientation: 'from-image' });
		} catch {
			/* fall back to <img> (e.g. HEIC on Safari decodes through the element) */
		}
	}
	const url = URL.createObjectURL(file);
	try {
		const img = new Image();
		img.decoding = 'async';
		img.src = url;
		await img.decode();
		return img;
	} finally {
		setTimeout(() => URL.revokeObjectURL(url), 1000);
	}
}

export async function downscaleToJpeg(file: Blob, maxEdge = MAX_EDGE, quality = 0.85): Promise<Blob> {
	const src = await decode(file);
	const w = 'naturalWidth' in src ? src.naturalWidth : src.width;
	const h = 'naturalHeight' in src ? src.naturalHeight : src.height;
	const scale = Math.min(1, maxEdge / Math.max(w, h));
	const cw = Math.round(w * scale);
	const ch = Math.round(h * scale);
	const canvas = document.createElement('canvas');
	canvas.width = cw;
	canvas.height = ch;
	const ctx = canvas.getContext('2d');
	if (!ctx) return file;
	ctx.imageSmoothingQuality = 'high';
	ctx.drawImage(src, 0, 0, cw, ch);
	if ('close' in src) src.close();
	const blob = await new Promise<Blob | null>((r) => canvas.toBlob(r, 'image/jpeg', quality));
	return blob ?? file;
}

/** Prepare and upload a photo. */
export async function uploadPhoto(file: Blob, kind: PhotoKind): Promise<Photo> {
	let blob: Blob = file;
	try {
		blob = await downscaleToJpeg(file);
	} catch {
		/* unsupported format in this browser: send the original and let the server decode it */
	}
	if (blob.size > MAX_BYTES) throw new Error('too_large');
	const form = new FormData();
	form.append('file', blob, blob === file && file instanceof File ? file.name : 'photo.jpg');
	form.append('kind', kind);
	return api.upload<Photo>('/photos', form);
}
