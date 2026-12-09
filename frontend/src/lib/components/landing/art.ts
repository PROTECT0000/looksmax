// Illustrations for the landing page mocks (no photos of real people or food are used).
// Rendered as SVG data URLs so the real VisionOverlay component can draw annotations on top.

function rng(seed: number) {
	return () => {
		seed = (seed * 16807) % 2147483647;
		return (seed - 1) / 2147483646;
	};
}

function riceGrains(): string {
	const r = rng(7);
	let out = '';
	for (let i = 0; i < 170; i++) {
		const a = r() * Math.PI * 2;
		const d = Math.sqrt(r());
		const x = 290 + Math.cos(a) * d * 88;
		const y = 310 + Math.sin(a) * d * 66;
		const rot = Math.round(r() * 180);
		const shade = 236 + Math.round(r() * 16);
		out += `<ellipse cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" rx="7" ry="3.2" transform="rotate(${rot} ${x.toFixed(1)} ${y.toFixed(1)})" fill="rgb(${shade},${shade - 4},${shade - 14})"/>`;
	}
	return out;
}

const plate = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 600">
<defs>
<radialGradient id="tb" cx="50%" cy="45%" r="75%"><stop offset="0" stop-color="#3a322c"/><stop offset="1" stop-color="#14110f"/></radialGradient>
<radialGradient id="pl" cx="45%" cy="40%" r="60%"><stop offset="0" stop-color="#fbf9f5"/><stop offset="1" stop-color="#ddd8cf"/></radialGradient>
<radialGradient id="rd" cx="40%" cy="35%" r="70%"><stop offset="0" stop-color="#7a4424"/><stop offset="1" stop-color="#3b1f10"/></radialGradient>
<radialGradient id="gl" cx="45%" cy="40%" r="70%"><stop offset="0" stop-color="#f0b84a"/><stop offset="1" stop-color="#c47f1e"/></radialGradient>
<filter id="sh" x="-20%" y="-20%" width="140%" height="140%"><feDropShadow dx="0" dy="10" stdDeviation="14" flood-color="#000" flood-opacity="0.55"/></filter>
</defs>
<rect width="800" height="600" fill="url(#tb)"/>
<g opacity="0.035" stroke="#fff" stroke-width="2">${Array.from({ length: 14 }, (_, i) => `<path d="M0 ${20 + i * 44} Q400 ${10 + i * 44} 800 ${26 + i * 44}" fill="none"/>`).join('')}</g>
<circle cx="400" cy="305" r="262" fill="url(#pl)" filter="url(#sh)"/>
<circle cx="400" cy="305" r="214" fill="#f7f4ef" stroke="#e6e1d8" stroke-width="3"/>
<ellipse cx="292" cy="318" rx="98" ry="76" fill="#efe9dc"/>
${riceGrains()}
<g>
<path d="M455 160 q30 -22 58 -4 q20 16 6 40 q-22 22 -52 10 q-24 -14 -12 -46z" fill="url(#rd)"/>
<path d="M520 190 q34 -12 52 12 q12 26 -14 40 q-30 12 -46 -8 q-12 -24 8 -44z" fill="url(#rd)"/>
<path d="M448 212 q26 -10 44 10 q10 22 -12 34 q-26 10 -40 -8 q-10 -20 8 -36z" fill="url(#rd)"/>
<path d="M440 170 q80 -40 140 20 q20 50 -40 70 q-70 20 -110 -30z" fill="#4a220e" opacity="0.6"/>
<circle cx="478" cy="170" r="4" fill="#a6643a"/><circle cx="540" cy="205" r="3" fill="#a6643a"/><circle cx="466" cy="226" r="3" fill="#a6643a"/>
</g>
<g>
<ellipse cx="532" cy="392" rx="62" ry="56" fill="#fbfaf6"/>
<path d="M486 380 q20 -34 52 -30 q40 6 48 36 q4 34 -30 50 q-40 14 -62 -12 q-14 -20 -8 -44z" fill="#c9341f"/>
<path d="M500 384 q18 -20 40 -14 q24 8 24 28 q-4 24 -30 28 q-26 0 -34 -18z" fill="#e14a2b" opacity="0.8"/>
<circle cx="520" cy="372" r="5" fill="#f4a08a"/><circle cx="556" cy="402" r="4" fill="#f4a08a"/>
</g>
<g>
<ellipse cx="340" cy="452" rx="92" ry="46" fill="url(#gl)"/>
<path d="M290 440 q14 -12 30 -2 q8 14 -8 22 q-18 6 -22 -20z" fill="#e8d6a8"/>
<path d="M345 432 q18 -10 30 4 q4 16 -14 20 q-18 0 -16 -24z" fill="#e2cfa0"/>
<path d="M376 462 q16 -8 26 6 q2 14 -14 16 q-14 -2 -12 -22z" fill="#d8c08c"/>
<path d="M300 470 q14 -6 22 6 q0 12 -12 12 q-12 -4 -10 -18z" fill="#3d6b2a"/>
</g>
<g>
<path d="M286 160 q26 -26 58 -12 q22 18 8 44 q-22 24 -52 14 q-26 -14 -14 -46z" fill="#5d8a2c"/>
<path d="M298 170 q18 -14 36 -4 q12 12 2 26 q-16 12 -32 4 q-14 -10 -6 -26z" fill="#7aa83a"/>
<circle cx="312" cy="178" r="3" fill="#c8e08a"/><circle cx="330" cy="190" r="2.5" fill="#c8e08a"/>
</g>
<g opacity="0.95">
<ellipse cx="178" cy="210" rx="34" ry="12" transform="rotate(-30 178 210)" fill="#7fae52"/>
<ellipse cx="196" cy="236" rx="30" ry="11" transform="rotate(-18 196 236)" fill="#d6ecb8" stroke="#7fae52" stroke-width="5"/>
</g>
</svg>`;

const face = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 800">
<defs><linearGradient id="bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#222226"/><stop offset="1" stop-color="#111113"/></linearGradient>
<radialGradient id="sk" cx="50%" cy="45%" r="60%"><stop offset="0" stop-color="#2c2c31"/><stop offset="1" stop-color="#1d1d21"/></radialGradient></defs>
<rect width="600" height="800" fill="url(#bg)"/>
<path d="M240 600 L238 720 C200 742 120 752 40 800 L560 800 C480 752 400 742 362 720 L360 600 Z" fill="#1a1a1e" stroke="#e6e6ea" stroke-opacity="0.35" stroke-width="2.5"/>
<path d="M300 120 C390 120 440 190 440 300 C440 380 432 450 412 520 C395 575 350 615 300 615 C250 615 205 575 188 520 C168 450 160 380 160 300 C160 190 210 120 300 120 Z" fill="url(#sk)" stroke="#e6e6ea" stroke-opacity="0.85" stroke-width="3"/>
<path d="M162 350 C138 345 136 420 166 432 M438 350 C462 345 464 420 434 432" fill="none" stroke="#e6e6ea" stroke-opacity="0.6" stroke-width="3"/>
<path d="M163 292 C148 170 220 92 305 92 C392 92 456 162 438 292 C426 232 398 204 300 199 C206 204 178 232 163 292 Z" fill="#323238"/>
<g fill="none" stroke="#e6e6ea" stroke-linecap="round">
<path d="M213 334 Q250 314 284 328 M316 328 Q350 314 387 334" stroke-width="8" stroke-opacity="0.85"/>
<path d="M218 377 Q248 356 278 377 Q248 392 218 377 Z M322 377 Q352 356 382 377 Q352 392 322 377 Z" stroke-width="2.5" stroke-opacity="0.8"/>
<path d="M300 362 L291 446 Q300 470 318 459" stroke-width="2.5" stroke-opacity="0.7"/>
<path d="M258 530 Q300 514 342 530 Q300 554 258 530 Z M262 531 Q300 538 338 531" stroke-width="2.5" stroke-opacity="0.75"/>
</g>
<circle cx="248" cy="375" r="9" fill="#e6e6ea" opacity="0.85"/><circle cx="352" cy="375" r="9" fill="#e6e6ea" opacity="0.85"/>
<ellipse cx="205" cy="455" rx="26" ry="16" fill="#e0605a" opacity="0.18"/>
</svg>`;

const toUrl = (svg: string) => `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;

export const plateArt = { src: toUrl(plate), width: 800, height: 600 };
export const faceArt = { src: toUrl(face), width: 600, height: 800 };
