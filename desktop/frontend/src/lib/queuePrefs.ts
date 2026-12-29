// Two app-only download-queue preferences (C6-R13: localStorage, never settings.json), from GitHub issue 113:
// whether a finished download's summary opens by itself, and whether a new job shows its tracks already open.
// Stores, so the Downloads view follows a change made in Settings at once.
import { writable } from 'svelte/store';

export const SUMMARY_KEY = 'antra.free.summary_auto', TRACKS_KEY = 'antra.free.tracks_open';
const get = (k: string): string | null => { try { return localStorage.getItem(k); } catch { return null; } };
const put = (k: string, v: string) => { try { localStorage.setItem(k, v); } catch { /* this session only */ } };

function pref(key: string, fallback: boolean) {
  const v = get(key);
  const s = writable(v === null ? fallback : v === '1');
  return { subscribe: s.subscribe, set(on: boolean) { put(key, on ? '1' : '0'); s.set(on); } };
}

/** Open the summary by itself when a download ends (default on, as before). Off: only the job's Summary button opens it. */
export const summaryAuto = pref(SUMMARY_KEY, true);
/** New jobs show their track list open (default off, as before). Show all / Hide all and each job's own toggle still win. */
export const tracksOpen = pref(TRACKS_KEY, false);
