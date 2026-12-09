// English dictionary, assembled from per-area files in ./en. Every key must also exist in ./id (enforced by types).
import { core } from './en/core.js';
import { landing } from './en/landing.js';
import { onboarding } from './en/onboarding.js';
import { today } from './en/today.js';
import { nutrition } from './en/nutrition.js';
import { train } from './en/train.js';
import { coach } from './en/coach.js';
import { me } from './en/me.js';

export const en: Record<string, string> = { ...core, ...landing, ...onboarding, ...today, ...nutrition, ...train, ...coach, ...me };
