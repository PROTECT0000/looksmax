<script lang="ts">
	// Landing mock of the face report overlay on an AI-generated sample face (no real person). Placeholder data only.
	import VisionOverlay from '#lib/components/vision/VisionOverlay.svelte';
	import { t } from '#lib/i18n/i18n.svelte.js';
	import type { Annotation } from '#lib/api/types.js';

	let selectedId = $state<string | null>(null);
	const annotations = $derived<Annotation[]>([
		{ id: 'upper', kind: 'line', label: t('landing.face_upper'), category: 'thirds', coords: [0.3, 0.175, 0.7, 0.175], payload: { title: t('landing.face_upper'), detail: t('landing.face_upper_detail') } },
		{ id: 'middle', kind: 'line', label: t('landing.face_middle'), category: 'thirds', coords: [0.28, 0.31, 0.72, 0.31], payload: { title: t('landing.face_middle'), detail: t('landing.face_middle_detail') } },
		{ id: 'lower', kind: 'line', label: t('landing.face_lower'), category: 'thirds', coords: [0.3, 0.455, 0.7, 0.455], payload: { title: t('landing.face_lower'), detail: t('landing.face_lower_detail') } },
		{ id: 'chin', kind: 'point', label: t('landing.face_chin'), category: 'landmark', coords: [0.5, 0.63], payload: { title: t('landing.face_chin'), detail: t('landing.face_chin_detail') } },
		{ id: 'brow', kind: 'point', label: t('landing.face_brow'), category: 'landmark', coords: [0.5, 0.31], payload: { title: t('landing.face_brow'), detail: t('landing.face_middle_detail') } },
		{ id: 'red', kind: 'point', label: t('landing.face_spot'), category: 'redness', coords: [0.37, 0.48], payload: { title: t('landing.face_spot'), detail: t('landing.face_spot_detail') } }
	]);
</script>

<VisionOverlay src="/landing/face-chad.webp" width={900} height={900} alt={t('landing.face_alt')} {annotations} bind:selectedId rounded="rounded-[20px]" />
