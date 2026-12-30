<script lang="ts">
  // F5c library upgrade, on the album screen: how many of this album's files are 16-bit FLAC (Go UpgradeScan, no
  // network), a button that fetches 24-bit masters for them through the normal download path (UpgradeRelease),
  // and the progress and result (UpgradeStatus, polled while it runs). A file is replaced only after its new one is checked.
  import { onDestroy } from 'svelte';
  import { UpgradeScan, UpgradeRelease, UpgradeStatus } from '../../lib/api';
  import { toast } from '../../lib/toast';
  import { t } from '../../lib/i18n';

  let { id }: { id: string } = $props();
  type State = { running: boolean; release: string; total: number; done: number; upgraded: number; no_master: number; failed: number; current: string; notes: string[];
    bytes: number; size: number; service: string; peer: string; place: number };
  const mb = (b: number) => (b / 1048576).toFixed(1);
  function detail(s: State): string {
    if (s.peer) return t('local.upgrade_peer', { peer: s.peer, place: s.place });
    if (s.service && s.place > 0) return t('local.upgrade_wait', { service: s.service, place: s.place });
    if (s.bytes > 0) return s.size > 0 ? t('local.upgrade_bytes', { done: mb(s.bytes), total: mb(s.size) }) : t('local.upgrade_bytes_open', { done: mb(s.bytes) });
    return t('local.upgrade_looking');
  }
  let n = $state(0);
  let st = $state<State | null>(null);
  let timer: ReturnType<typeof setInterval> | undefined;

  async function poll() {
    try {
      const s = (await UpgradeStatus()) as State;
      st = s.release === id ? s : null;
      if (!s.running) { clearInterval(timer); timer = undefined; n = (await UpgradeScan(id)) ?? 0; }
    } catch { /* keep the last */ }
  }
  $effect(() => {
    const rid = id;
    void UpgradeScan(rid).then((c) => { if (rid === id) n = c ?? 0; }).catch(() => {});
    void poll().then(() => { if (st?.running && !timer) timer = setInterval(poll, 1000); });
  });
  onDestroy(() => clearInterval(timer));

  async function start() {
    try { await UpgradeRelease(id); await poll(); if (!timer) timer = setInterval(poll, 1000); }
    catch (e) { toast(t('local.upgrade_failed', { why: String(e) }), { tone: 'error' }); }
  }
</script>

{#if st?.running}
  <p class="t-12 ink-3" role="status">{t('local.upgrade_running', { done: st.done + 1, total: st.total, current: st.current })}</p>
  <p class="t-12 ink-3">{detail(st)}</p>
{:else}
  {#if n > 0}<button class="btn quiet" title={t('local.upgrade_help')} onclick={start}>{t('local.upgrade', { n })}</button>{/if}
  {#if st && st.done > 0}
    <p class="t-12 ink-3" role="status">{t('local.upgrade_done', { upgraded: st.upgraded, no_master: st.no_master, failed: st.failed })}</p>
    {#each st.notes as note (note)}<p class="t-12 ink-3">{note}</p>{/each}
  {/if}
{/if}
