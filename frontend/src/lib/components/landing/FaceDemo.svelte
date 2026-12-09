<script lang="ts">
	// Landing mock of the face report overlay on a line-art face (no real person). Placeholder data only.
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Annotation } from '#lib/api/types.js';
	import { faceArt } from './art.js';

	let selectedId = $state<string | null>(null);
	const annotations = $derived<Annotation[]>([
		{ id: 'upper', kind: 'line', label: t('landing.face_upper'), category: 'thirds', coords: [0.2, 0.249, 0.8, 0.249], payload: { title: t('landing.face_upper'), detail: t('landing.face_upper_detail') } },
		{ id: 'middle', kind: 'line', label: t('landing.face_middle'), category: 'thirds', coords: [0.18, 0.41, 0.82, 0.41], payload: { title: t('landing.face_middle'), detail: t('landing.face_middle_detail') } },
		{ id: 'lower', kind: 'line', label: t('landing.face_lower'), category: 'thirds', coords: [0.2, 0.575, 0.8, 0.575], payload: { title: t('landing.face_lower'), detail: t('landing.face_lower_detail') } },
		{ id: 'chin', kind: 'point', label: t('landing.face_chin'), category: 'landmark', coords: [0.5, 0.768], payload: { title: t('landing.face_chin'), detail: t('landing.face_chin_detail') } },
		{ id: 'brow', kind: 'point', label: t('landing.face_brow'), category: 'landmark', coords: [0.5, 0.41], payload: { title: t('landing.face_brow'), detail: t('landing.face_middle_detail') } },
		{ id: 'red', kind: 'point', label: t('landing.face_spot'), category: 'redness', coords: [0.342, 0.569], payload: { title: t('landing.face_spot'), detail: t('landing.face_spot_detail') } }
	]);
</script>

<VisionOverlay
	src={faceArt.src}
	width={faceArt.width}
	height={faceArt.height}
	alt={t('landing.face_alt')}
	{annotations}
	bind:selectedId
	rounded="rounded-[20px]"
/>
