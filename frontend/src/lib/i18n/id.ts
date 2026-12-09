// Indonesian dictionary, assembled from per-area files in ./id (each typed against its English twin).
import { core } from './id/core.js';
import { landing } from './id/landing.js';
import { onboarding } from './id/onboarding.js';
import { today } from './id/today.js';
import { nutrition } from './id/nutrition.js';
import { train } from './id/train.js';
import { coach } from './id/coach.js';
import { me } from './id/me.js';

export const id: Record<string, string> = { ...core, ...landing, ...onboarding, ...today, ...nutrition, ...train, ...coach, ...me };
