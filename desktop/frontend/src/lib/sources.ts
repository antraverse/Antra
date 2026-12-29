// The Sources screen's facts and rules. Pure: no window.go. Every source in Settings' source order, what it gives at
// best (internal/format: the gateway's hires|lossless|... qualities), which pasted links it opens (internal/links), its
// live state (the public status page for gateway sources, DiagnoseNetwork for direct ones) and whether the user's
// order uses it (Settings > Sources & sync: Auto skips disabled_sources, Custom uses source_order only).
import { cleanOrder } from './sourceOrder';

export interface Quality { codec: string; bits?: number; khz?: number; lossless: boolean }
export interface Source {
  id: string;
  name: string;
  kind: 'gateway' | 'direct';
  best: Quality;
  /** Other codecs it can give (lossy ones are kept as they come). */
  also: string[];
  /** Link kinds of its own that can be pasted; empty = only reached by matching a track from another service. */
  links: ('track' | 'album' | 'playlist')[];
  /** DiagnoseNetwork's probe label (direct sources only). */
  probe?: string;
}

const FLAC = (bits: number, khz?: number): Quality => ({ codec: 'FLAC', bits, khz, lossless: true });
const ALL: Source['links'] = ['track', 'album', 'playlist'];

/** In Settings' order (format.Sources). */
export const SOURCES: Source[] = [
  { id: 'tidal', name: 'TIDAL', kind: 'gateway', best: FLAC(24, 192), also: ['FLAC 16-bit', 'AAC'], links: ALL },
  { id: 'qobuz', name: 'Qobuz', kind: 'gateway', best: FLAC(24, 192), also: ['FLAC 16-bit', 'MP3'], links: ALL },
  { id: 'amazon', name: 'Amazon Music', kind: 'gateway', best: FLAC(24, 192), also: ['FLAC 16-bit', 'Opus'], links: ALL },
  { id: 'deezer', name: 'Deezer', kind: 'gateway', best: FLAC(16, 44.1), also: ['MP3'], links: ALL },
  { id: 'apple', name: 'Apple Music', kind: 'gateway', best: { codec: 'ALAC', bits: 24, lossless: true }, also: ['AAC'], links: ALL },
  { id: 'netease', name: 'NetEase Cloud Music', kind: 'direct', best: FLAC(16), also: ['MP3'], links: [], probe: 'NetEase FLAC site' },
  { id: 'youtube', name: 'YouTube Music', kind: 'direct', best: { codec: 'Opus', lossless: false }, also: ['MP3'], links: ALL, probe: 'YouTube Music' },
  { id: 'jiosaavn', name: 'JioSaavn', kind: 'direct', best: { codec: 'MP3', lossless: false }, also: [], links: [], probe: 'JioSaavn' },
  { id: 'soulseek', name: 'Soulseek', kind: 'direct', best: { codec: 'FLAC', bits: 24, lossless: true }, also: ['MP3 320'], links: [] },
];

/** "FLAC · 24-bit / 192 kHz", "ALAC · up to 24-bit", "Opus" */
export function qualityText(q: Quality): string {
  if (!q.bits) return q.codec;
  return q.khz ? `${q.codec} · ${q.bits}-bit / ${q.khz} kHz` : `${q.codec} · up to ${q.bits}-bit`;
}

export type Use = { on: boolean; rank: number | null };
// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Prefs = Record<string, any> | null;

/** Whether the user's settings let a source be tried; in Custom, its place in the order. null prefs = not known yet. */
export function useOf(prefs: Prefs, id: string): Use | null {
  if (!prefs) return null;
  if (prefs.source_mode === 'custom') {
    const i = cleanOrder(prefs.source_order).indexOf(id);
    return { on: i >= 0, rank: i >= 0 ? i + 1 : null };
  }
  const off: string[] = Array.isArray(prefs.disabled_sources) ? prefs.disabled_sources : [];
  return { on: !off.includes(id), rank: null };
}

/** The Settings row that changes it (Settings' area#key target). */
export const settingFor = (prefs: Prefs): string => (prefs?.source_mode === 'custom' ? 'sources#source_order' : 'sources#disabled_sources');

export type Live = 'loading' | 'ok' | 'slow' | 'down' | 'restocking' | 'unknown' | 'error' | 'unchecked';

export interface Health { updated?: string; services?: Record<string, { status: string; uptime24h?: number }>; err?: string }
export interface Probe { label: string; stage: string }

/** The status page's words, mapped onto the app's three levels; anything new stays unknown rather than green. */
export function levelOf(status: string | undefined): Live {
  const s = (status ?? '').toLowerCase();
  if (s === 'operational' || s === 'up' || s === 'ok') return 'ok';
  if (s === 'restocking') return 'restocking'; // free pool empty: Antra-GO got the last accounts
  if (/degraded|partial|slow/.test(s)) return 'slow';
  if (/down|outage|offline/.test(s)) return 'down';
  return 'unknown';
}

/**
 * The live state shown for a source. Gateway: undefined health = still loading, an error = error (never a guess),
 * a source the page does not list = unknown. Direct: not checked until the user asks (probes undefined),
 * null probes = the check is running.
 */
export function liveOf(src: Source, health: Health | undefined, probes: Probe[] | null | undefined): Live {
  if (src.kind === 'gateway') {
    if (health === undefined) return 'loading';
    if (health.err) return 'error';
    const s = health.services?.[src.id];
    return s ? levelOf(s.status) : 'unknown';
  }
  if (probes === undefined) return 'unchecked';
  if (probes === null) return 'loading';
  const p = probes.find((x) => x.label === src.probe);
  if (!p) return 'unknown';
  return p.stage === 'ok' ? 'ok' : 'down';
}

/** "4 of 5 working": counts only sources whose state is known to be ok, out of those shown. */
export function working(states: Live[]): { ok: number; total: number } {
  return { ok: states.filter((s) => s === 'ok').length, total: states.length };
}

/** 99.86 -> "99.9%"; 100 -> "100%"; missing -> "" */
export function uptimeText(u: number | undefined): string {
  if (typeof u !== 'number' || !Number.isFinite(u)) return '';
  return (u >= 99.95 ? '100' : u.toFixed(1)) + '%';
}

/** The Antra or Antra-GO rows, in reading order (locales/en/sources.json compare.<row>.{label,free,go}). */
export const COMPARE_ROWS = ['price', 'access', 'at_once', 'per_day', 'busy', 'pools', 'status', 'open_source'] as const;

const ORD = new Intl.PluralRules('en', { type: 'ordinal' });
const SUFFIX: Record<string, string> = { one: 'st', two: 'nd', few: 'rd', other: 'th' };
/** 1 -> "1st", 2 -> "2nd", 11 -> "11th" */
export const ordinal = (n: number): string => `${n}${SUFFIX[ORD.select(n)]}`;
