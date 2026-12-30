<script lang="ts" module>
  // jobs seen on Soulseek: the peer wait clears when the transfer starts and the source is set only once a row is
  // saved, so the button would vanish mid-transfer (QA301-B7); kept for the app's life, across routes
  const slskJobs = new Set<string>();
</script>

<script lang="ts">
  // One job (from Antra-GO's Group): its developing cover, name, "9 of 14", one state line, failed rows inline, all rows on
  // demand, and the actions that fit (Cancel while it waits or runs; Retry failed, Summary and Export once it ended).
  import { onMount } from 'svelte';
  import Icon from '../ui/Icon.svelte';
  import Kebab, { type MenuItem } from '../ui/Kebab.svelte';
  import Develop from './Develop.svelte';
  import TrackRows from './TrackRows.svelte';
  import { jobCounts, jobProgress, finished, etaText, sourcesLine, EXPORT_FORMATS, type Job } from '../../lib/downloads';
  import { lightFor, localLight } from '../../lib/light';
  import { OpenSoulseekWeb, SoulseekStatus } from '../../lib/api';
  import { toast } from '../../lib/toast';
  import { t } from '../../lib/i18n';

  // `open` (the track list) is the view's, so Show all / Hide all can set every job at once (issue 113)
  let { job, paused, open = false, ontoggle, paceMs = 0, sinceMs = 0, speeds = {}, oncancel, onretry, onretryfailed, ondismiss, onshow, onsummary, onexport }: {
    job: Job; paused: boolean; open?: boolean; ontoggle: (id: string, open: boolean) => void; paceMs?: number; sinceMs?: number; speeds?: Record<string, number>;
    oncancel: (id: string) => void; onretry: (id: string) => void; onretryfailed: (id: string) => void; ondismiss: (id: string) => void;
    onshow: (id: string) => void; onsummary: (id: string) => void; onexport: (id: string, format: string) => void;
  } = $props();

  const c = $derived(jobCounts(job));
  const progress = $derived(jobProgress(job));
  const over = $derived(finished(job));
  let anchor = $state<HTMLElement | null>(null);
  const compact = $derived(job.state === 'queued' && c.saved === 0);
  const art = $derived(job.art.startsWith('https://') ? job.art : '');
  const src = $derived(sourcesLine(job.sources)); // "Amazon Music 2 · Deezer 1": what served the saved tracks

  const line = $derived.by(() => {
    if (job.state === 'stopped') return t('downloads.job.stopped');
    if (over) {
      if (c.failed) return t('downloads.job.failed', { count: c.failed });
      // every track was already there: say so, like the summary does
      return job.counts.done === 0 && job.counts.skipped > 0 ? t('downloads.job.in_library') : t('downloads.job.saved');
    }
    if (job.state === 'queued') return paused ? t('downloads.job.paused') : t('downloads.job.waiting');
    if (!c.running) return t('downloads.job.starting');
    const eta = paceMs ? etaText(paceMs * c.left - sinceMs) : '';
    return t('downloads.job.running', { title: c.running.title }) + (eta ? ` · ${eta}` : '');
  });

  // owner 2026-12-31: Soulseek's own page shows the whole transfer (peers, queue, speed); offer it where Soulseek is at work
  const onSoulseek = $derived.by(() => {
    if (job.rows.some((r) => r.source === 'soulseek' || !!r.wait?.peer || r.wait?.service === 'soulseek')) slskJobs.add(job.id);
    return slskJobs.has(job.id);
  });
  async function openSlskd() {
    try {
      const st = (await SoulseekStatus()) as { web_user: string; web_pass: string };
      await OpenSoulseekWeb();
      if (st.web_user) toast(t('settings.slsk_web_help', { user: st.web_user, pass: st.web_pass }));
    } catch { toast(t('downloads.job.slskd_failed'), { tone: 'error' }); }
  }

  const exportItems = (): MenuItem[] => EXPORT_FORMATS.map((f) => ({ label: t(`downloads.export.${f}`), run: () => onexport(job.id, f) }));

  let el: HTMLElement;
  onMount(() => {
    let live = true;
    // the card takes its own release's light: the develop edge, the running row and the count follow the cover
    if (art) void lightFor(art).then((l) => { if (live && l && el) localLight(el, l); });
    return () => { live = false; };
  });
</script>

<article class="group" class:compact bind:this={el} aria-labelledby="g-{job.id}">
  <div class="head">
    <Develop src={art} {progress} size={compact ? 88 : 140} label={t('downloads.job.cover', { name: job.name, done: c.saved, total: c.total })} />
    <div class="meta">
      <h3 class="t-22" id="g-{job.id}" title={job.name}><bdi>{job.name}</bdi></h3>
      {#if !compact}<p class="count num" aria-hidden="true"><span class="n">{c.saved}</span><span class="of t-16"> / {c.total}</span></p>{/if}
      <p class="t-14 line" class:bad={over && c.failed > 0} class:live={!!c.running && !paused}><bdi>{line}</bdi></p>
      {#if src}<p class="t-12 src num">{src}</p>{/if}
      <div class="acts">
        {#if job.rows.length}<button class="btn quiet tog" aria-expanded={open} aria-controls="r-{job.id}" onclick={() => ontoggle(job.id, !open)}>
          {open ? t('downloads.job.hide') : t('downloads.job.show', { count: c.total })}<Icon name="chevron-down" size={16} class={open ? 'up' : ''} />
        </button>{/if}
        {#if onSoulseek}<button class="btn quiet" onclick={() => void openSlskd()}>{t('downloads.job.slskd')}</button>{/if}
        {#if !over}<button class="btn quiet" aria-label={t('downloads.job.cancel_label', { name: job.name })} onclick={() => oncancel(job.id)}>{t('downloads.job.cancel')}</button>{/if}
        {#if over && c.failed}<button class="btn quiet" onclick={() => onretryfailed(job.id)}><Icon name="retry" size={16} />{t('downloads.job.retry_failed')}</button>{/if}
        {#if over && job.summary}<button class="btn quiet" onclick={() => onsummary(job.id)}>{t('downloads.job.summary')}</button>
          <button class="btn quiet" aria-haspopup="menu" aria-expanded={!!anchor} onclick={(e) => (anchor = anchor ? null : (e.currentTarget as HTMLElement))}>{t('downloads.summary.export')}<Icon name="chevron-down" size={16} /></button>{/if}
      </div>
    </div>
  </div>
  {#if anchor}<Kebab items={exportItems()} {anchor} align="start" label={t('downloads.summary.export')} onclose={() => (anchor = null)} />{/if}
  {#if open || c.failed}
    <div id="r-{job.id}">
      <TrackRows rows={job.rows} jobState={job.state} only={open ? undefined : (r) => r.state === 'failed'} {speeds} {onretry} {ondismiss} {onshow} />
      {#if open && job.more_rows > 0}<p class="t-12 ink-3 more">{t('downloads.job.more_rows', { count: job.more_rows })}</p>{/if}
    </div>
  {/if}
</article>

<style>
  .group { padding: 20px 0; }
  .compact { padding: 14px 0; }
  .compact h3 { font-size: var(--fs-16); line-height: 24px; }
  .head { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 24px; align-items: end; }
  .meta { display: flex; flex-direction: column; min-width: 0; padding-bottom: 2px; }
  h3 { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .count { margin-top: 14px; line-height: 1; }
  .n { font-size: 40px; font-weight: 600; letter-spacing: -0.03em; color: var(--ink); }
  .of { color: var(--ink-3); font-weight: 500; }
  .line { margin-top: 10px; color: var(--ink-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .line.live::before { content: ''; display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: var(--light); margin-right: 8px; vertical-align: 2px; }
  .line.bad { color: var(--negative); }
  .src { margin-top: 4px; color: var(--ink-3); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .acts { display: flex; align-items: center; gap: 2px; margin: 6px 0 -6px -10px; flex-wrap: wrap; }
  .tog :global(.icon) { transition: transform var(--t-2, 200ms) var(--ease-out, ease); }
  .tog :global(.up) { transform: rotate(180deg); }
  .more { margin: 8px 0 0 48px; }
  @container (max-width: 720px) { .n { font-size: 32px; } }
</style>
