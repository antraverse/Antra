<script lang="ts">
  // A finished or cancelled job as a small tile under the running ones (owner 2026-12-31: what is downloading goes on top,
  // what is done goes below as small boxes). The tile opens the job's summary; Retry failed and Show in folder stay one click.
  import Icon from '../ui/Icon.svelte';
  import { jobCounts, type Job } from '../../lib/downloads';
  import { t } from '../../lib/i18n';

  let { job, onretryfailed, onshow, onsummary }: {
    job: Job; onretryfailed: (id: string) => void; onshow: (rowID: string) => void; onsummary: (id: string) => void;
  } = $props();

  const c = $derived(jobCounts(job));
  const art = $derived(job.art.startsWith('https://') ? job.art : '');
  const saved = $derived(job.rows.find((r) => r.state === 'done'));
  const line = $derived(
    job.state === 'stopped' ? t('downloads.job.stopped')
      : c.failed ? t('downloads.job.failed', { count: c.failed })
      : job.counts.done === 0 && job.counts.skipped > 0 ? t('downloads.job.in_library') : t('downloads.job.saved'));
</script>

<li class="tile">
  <button class="body" disabled={!job.summary} title={job.name} aria-label={t('downloads.job.cover', { name: job.name, done: c.saved, total: c.total })}
    onclick={() => onsummary(job.id)}>
    {#if art}<img src={art} alt="" loading="lazy" />{:else}<span class="ph"><Icon name="music" size={18} /></span>{/if}
    <span class="txt">
      <span class="name t-14"><bdi>{job.name}</bdi></span>
      <span class="t-12 num line" class:bad={c.failed > 0}>{c.saved}/{c.total} · {line}</span>
    </span>
  </button>
  <span class="acts">
    {#if c.failed}<button class="btn quiet icon" title={t('downloads.job.retry_failed')} aria-label={t('downloads.job.retry_failed')} onclick={() => onretryfailed(job.id)}><Icon name="retry" size={16} /></button>{/if}
    {#if saved}<button class="btn quiet icon" title={t('downloads.row.folder')} aria-label={t('downloads.row.folder')} onclick={() => onshow(saved.id)}><Icon name="folder" size={16} /></button>{/if}
  </span>
</li>

<style>
  .tile { --cv: clamp(44px, 4.2cqi, 84px); display: flex; align-items: center; gap: 2px; min-width: 0; padding: clamp(6px, 0.6cqi, 10px); border-radius: 12px; background: var(--surface); }
  .body { flex: 1; min-width: 0; display: flex; align-items: center; gap: clamp(10px, 1cqi, 16px); padding: 0; background: none; border: 0; color: inherit; font: inherit; text-align: left; cursor: pointer; border-radius: 8px; }
  .body:disabled { cursor: default; }
  img, .ph { width: var(--cv); height: var(--cv); flex: none; border-radius: 8px; object-fit: cover; }
  .ph { display: grid; place-items: center; background: var(--control); color: var(--ink-3); }
  .txt { display: flex; flex-direction: column; min-width: 0; }
  .name, .line { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .name { color: var(--ink); font-size: clamp(var(--fs-14), 1.05cqi, var(--fs-16)); }
  .line { color: var(--ink-3); }
  .line.bad { color: var(--negative); }
  .acts { display: flex; flex: none; }
  .icon { width: 32px; height: 32px; padding: 0; justify-content: center; }
</style>
