// The one download queue store for the app (lives across routes so a job that ends while Settings is open still plays
// its sound and keeps its summary for later). Real bindings through lib/api; logic in lib/downloads.ts.
import { writable, get } from 'svelte/store';
import { createDownloads, toShow, type Job } from '../../lib/downloads';
import { summaryAuto } from '../../lib/queuePrefs';
import { playJobEnd } from '../../lib/sfx';
import { getSound, getSoundVol } from '../../lib/palette';
import {
  DownloadStatus, DownloadPause, DownloadResume, DownloadCancel, DownloadCancelAll, DownloadClearFinished, DownloadRetry,
  DownloadRetryFailed, DownloadDismiss,
} from '../../lib/api';

export const downloads = createDownloads({
  status: () => DownloadStatus(),
  sleep: (ms, signal) => new Promise((r) => { const id = setTimeout(r, ms); signal.addEventListener('abort', () => clearTimeout(id)); }),
  pause: () => DownloadPause(), resume: () => DownloadResume(), cancel: (id) => DownloadCancel(id), cancelAll: () => DownloadCancelAll(),
  clearFinished: () => DownloadClearFinished(), retry: (id) => DownloadRetry(id), retryFailed: (id) => DownloadRetryFailed(id),
  dismiss: (id) => DownloadDismiss(id),
});

/** Ended jobs whose summary has not been seen yet, oldest first (the view shows the first). */
export const unseen = writable<string[]>([]);
/** Track lists the user opened or closed, by job id (kept across routes; a job not in it follows the default). */
export const expanded = writable<Record<string, boolean>>({});
/** Finished job ids, most recently ended first (kept across routes, like expanded). */
export const endedOrder = writable<string[]>([]);

downloads.onEnd((jobs: Job[]) => {
  // v2 FEAT-13: an end that saved nothing (all skipped, all failed) stays silent
  if (jobs.some((j) => (j.summary?.Done ?? 0) > 0)) playJobEnd(getSound(), getSoundVol()); // C6-R9: once when jobs end (Cancel all ending several in one poll is still one sound), never per track
  const ids = toShow(jobs, get(summaryAuto)); // issue 113: with the summary off, only a job that asks something opens
  unseen.update((l) => [...l, ...ids.filter((id) => !l.includes(id))]);
});
