<script lang="ts">
  // Sources (route `sources`, id `compare` scrolls to the Antra-GO card): every source in Settings' source order, what
  // it gives at best, which links it opens, its live state and whether the user's settings use it (lib/sources).
  // Live state is never assumed: gateway sources read the public status page (Go SourceHealth, cached a minute),
  // direct sources are "Not checked" until the user runs the connection check (DiagnoseNetwork).
  import { onMount, tick } from 'svelte';
  import { route, go } from '../../lib/route';
  import { t } from '../../lib/i18n';
  import { Settings as getSettings, SourceHealth, SourcesFor, GatewayStatus, DiagnoseNetwork, OpenExternal, RemoteConfig } from '../../lib/api';
  import { SOURCES, qualityText, useOf, settingFor, liveOf, working, uptimeText, ordinal, type Health, type Probe, type Live, type Source } from '../../lib/sources';
  import { CATALOG, choiceLabel } from '../../lib/settingsCatalog';
  import { STATUS_URL } from '../../lib/links';
  import Icon from '../../components/ui/Icon.svelte';
  import Compare from '../../components/sources/Compare.svelte';

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  let prefs = $state<Record<string, any> | null>(null);
  let health = $state<Health | undefined>(undefined); // undefined = first read still running
  let probes = $state<Probe[] | null | undefined>(undefined); // undefined = not checked, null = checking
  let you = $state<{ level: string; ms: number } | null>(null);
  let offers = $state<string[] | null>(null);
  let refreshing = $state(false);
  let now = $state(Date.now());

  const gateway = SOURCES.filter((s) => s.kind === 'gateway');
  const direct = SOURCES.filter((s) => s.kind === 'direct');
  const fmtRow = CATALOG.find((r) => r.key === 'format')!;
  const fmt = $derived(prefs ? choiceLabel(fmtRow, String(prefs.format ?? 'flac')) : '');
  const states = $derived(gateway.map((s) => liveOf(s, health, probes)));
  const sum = $derived(working(states));

  async function readHealth() {
    try { health = (await SourceHealth()) as Health; } catch { health = { err: 'no answer' }; }
  }
  async function refresh() {
    refreshing = true; // keep what is shown while the new answer comes (no flash back to "Checking")
    await Promise.all([readHealth(), GatewayStatus().then((s) => (you = s)).catch(() => {})]);
    now = Date.now();
    refreshing = false;
  }
  async function checkDirect() {
    probes = null;
    try { probes = (((await DiagnoseNetwork()) as { antra?: Probe[] }).antra ?? []); } catch { probes = []; }
  }
  // F6: sources the signed remote config switches off, with the note to show (id -> note)
  let remoteOff = $state<Record<string, string>>({});
  onMount(() => {
    RemoteConfig().then((r) => (remoteOff = r?.disabled ?? {})).catch(() => {});
    getSettings().then((p) => {
      prefs = { ...p };
      return SourcesFor(String(p.format ?? 'flac'), !!p.allow_16bit_fallback).then((o) => (offers = o ?? []));
    }).catch(() => {});
    void refresh();
    const tickT = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(tickT);
  });

  // opened as sources/compare (Settings > About): bring the card into view and put focus on its title
  $effect(() => {
    if ($route.id !== 'compare') return;
    void tick().then(() => {
      const h = document.getElementById('compare-title');
      h?.scrollIntoView({ block: 'start', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
      h?.focus({ preventScroll: true });
    });
  });

  const rtf = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
  function ago(iso: string | undefined): string {
    const ms = iso ? Date.parse(iso) : NaN;
    if (Number.isNaN(ms)) return '';
    const m = Math.round((ms - now) / 60_000);
    return Math.abs(m) < 60 ? rtf.format(m, 'minute') : rtf.format(Math.round(m / 60), 'hour');
  }
  const useText = (s: Source): string => {
    const u = useOf(prefs, s.id);
    if (!u) return t('sources.use.loading');
    if (!u.on) return t('sources.use.off');
    return u.rank ? t('sources.use.on_rank', { rank: ordinal(u.rank) }) : t('sources.use.on');
  };
  const linkText = (s: Source) => (s.links.length ? s.links.map((k) => t(`sources.link.${k}`)).join(', ') : t('sources.links_none'));
  const youText = $derived(you ? t(`sources.you.${['ok', 'slow', 'down'].includes(you.level) ? you.level : 'unknown'}`, { ms: you.ms }) : '');
</script>

{#snippet live(s: Source, st: Live)}
  {#if st === 'loading'}
    <span class="bar" aria-hidden="true"></span><span class="sr-only">{t('sources.live.loading')}</span>
  {:else}
    <span class="state"><span class="dot {st}" aria-hidden="true"></span>{t(`sources.live.${st}`)}</span>
    {#if st === 'down'}<span class="sub t-12 ink-3">{t('sources.live_down_hint')}</span>
    {:else if st === 'restocking'}<span class="sub t-12 ink-3">{t('sources.live_restocking_hint')}</span>
    {:else if s.kind === 'gateway' && uptimeText(health?.services?.[s.id]?.uptime24h)}
      <span class="sub t-12 ink-3 num">{t('sources.uptime', { pct: uptimeText(health?.services?.[s.id]?.uptime24h) })}</span>
    {/if}
  {/if}
{/snippet}

{#snippet table(list: Source[], label: string)}
  <div class="wrap">
    <table class="t-14">
      <caption class="sr-only">{label}</caption>
      <thead class="t-12 ink-3">
        <tr>
          <th scope="col" class="c-src">{t('sources.col.source')}</th>
          <th scope="col" class="c-best">{t('sources.col.best')}</th>
          <th scope="col" class="c-links">{t('sources.col.links')}</th>
          <th scope="col" class="c-live">{t('sources.col.live')}</th>
          <th scope="col" class="c-use">{t('sources.col.use')}</th>
        </tr>
      </thead>
      <tbody>
        {#each list as s (s.id)}
          {@const st = liveOf(s, health, probes)}
          {@const u = useOf(prefs, s.id)}
          <tr>
            <th scope="row" class="name">{s.name}</th>
            <td>
              <span class="num">{qualityText(s.best)}</span>
              <span class="sub t-12 ink-3">{s.best.lossless ? '' : t('sources.lossy') + (s.also.length ? ' · ' : '')}{s.also.length ? t('sources.also', { list: s.also.join(', ') }) : ''}</span>
            </td>
            <td class:ink-3={!s.links.length}>{linkText(s)}</td>
            <td>{@render live(s, st)}</td>
            <td>
              <button class="use" class:off={u && !u.on} onclick={() => go('settings', settingFor(prefs))}
                aria-label={t('sources.use.aria', { source: s.name, state: useText(s) })} title={t('sources.use.change')}>
                <span>{useText(s)}</span><Icon name="chevron-right" size={14} />
              </button>
              {#if u?.on && offers && !offers.includes(s.id)}<span class="sub t-12 ink-3">{t('sources.gives_not', { format: fmt })}</span>{/if}
              {#if s.id in remoteOff}<span class="sub t-12 remote-off">{t('sources.remote_off')}{remoteOff[s.id] ? ': ' + remoteOff[s.id] : ''}</span>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/snippet}

<div class="sources">
  <header class="top">
    <div class="head">
      <h1 class="t-22">{t('sources.title')}</h1>
      <p class="t-14 ink-2 lead">{t('sources.lead')}</p>
    </div>
    <div class="fresh">
      <p class="t-12 ink-3 num" aria-live="polite">
        {#if health === undefined}{t('sources.checking')}{:else if health.updated}{t('sources.checked', { time: ago(health.updated) })}{/if}
      </p>
      <button class="icon-btn" class:spin={refreshing} onclick={() => void refresh()} disabled={refreshing} aria-label={t('sources.refresh')} title={t('sources.refresh')}>
        <Icon name="refresh" size={18} />
      </button>
    </div>
  </header>

  <dl class="summary t-14" role="status">
    <div><dt class="ink-3 t-12">{t('sources.gateway')}</dt><dd class="num">{health && !health.err ? t('sources.working', sum) : '—'}</dd></div>
    <div><dt class="ink-3 t-12">{t('sources.you.label')}</dt><dd class="num">{youText || '—'}</dd></div>
  </dl>

  <section class="group" aria-labelledby="src-gw">
    <div class="ghead">
      <div>
        <h2 id="src-gw" class="t-16">{t('sources.gateway')}</h2>
        <p class="t-12 ink-3">{t('sources.gateway_note')}</p>
      </div>
      <button class="btn quiet" onclick={() => void OpenExternal(STATUS_URL).catch(() => {})}>{t('sources.status_page')}<Icon name="arrow-up-right" size={14} /></button>
    </div>
    {#if health?.err}
      <p class="err t-14" role="alert"><Icon name="alert-circle" size={16} />{t('sources.error', { why: health.err })}
        <button class="btn quiet" onclick={() => void refresh()}>{t('sources.retry')}</button></p>
    {/if}
    {@render table(gateway, t('sources.gateway'))}
    <p class="t-12 ink-3">{t('sources.matched_note')}</p>
  </section>

  <section class="group" aria-labelledby="src-direct">
    <div class="ghead">
      <div>
        <h2 id="src-direct" class="t-16">{t('sources.direct')}</h2>
        <p class="t-12 ink-3">{t('sources.direct_note')}</p>
      </div>
      <button class="btn" onclick={() => void checkDirect()} disabled={probes === null}>{probes === null ? t('sources.checking_direct') : t('sources.check_direct')}</button>
    </div>
    {@render table(direct, t('sources.direct'))}
  </section>

  <Compare />
</div>

<style>
  .sources { display: flex; flex-direction: column; gap: 40px; padding: 24px 0 64px; max-width: 1240px; animation: enter var(--t-3, 320ms) var(--ease-out, ease); }
  @keyframes enter { from { opacity: 0; transform: translateY(8px); } }
  @keyframes fade { from { opacity: 0; } }
  :global(:root[data-motion='still']) .sources { animation-name: fade; }
  @media (prefers-reduced-motion: reduce) { .sources { animation-name: fade; } }

  .top { display: flex; justify-content: space-between; align-items: flex-start; gap: 24px; flex-wrap: wrap; margin-bottom: -16px; }
  .head { display: flex; flex-direction: column; gap: 6px; }
  .lead { max-width: 68ch; }
  .fresh { display: flex; align-items: center; gap: 8px; }
  .icon-btn:disabled { opacity: .5; }
  .spin :global(.icon) { animation: spin 900ms linear infinite; }
  @keyframes spin { to { rotate: 360deg; } }
  @media (prefers-reduced-motion: reduce) { .spin :global(.icon) { animation: none; } }
  :global(:root[data-motion='still']) .spin :global(.icon) { animation: none; }

  .summary { display: flex; gap: 48px; flex-wrap: wrap; margin: 0; }
  .summary div { display: flex; flex-direction: column; gap: 2px; }
  .summary dd { margin: 0; font-weight: 500; }

  .group { display: flex; flex-direction: column; gap: 12px; }
  .ghead { display: flex; justify-content: space-between; align-items: flex-end; gap: 16px; flex-wrap: wrap; }
  .ghead > div { display: flex; flex-direction: column; gap: 4px; max-width: 72ch; }
  h2 { font-weight: 600; }

  .wrap { overflow-x: auto; border-radius: 20px; background: var(--surface); padding: 4px 24px; }
  table { width: 100%; min-width: 760px; border-collapse: collapse; }
  thead th { font-weight: 400; text-align: left; height: 40px; padding: 0 16px 0 0; }
  tbody tr { border-top: 1px solid var(--raised); }
  tbody :is(th, td) { text-align: left; vertical-align: top; padding: 14px 16px 14px 0; }
  .c-src { width: 20%; } .c-best { width: 24%; } .c-links { width: 20%; } .c-live { width: 18%; } .c-use { width: 18%; }
  .name { font-weight: 500; }
  .sub { display: block; margin-top: 2px; }
  .sub:empty { display: none; }

  .state { display: inline-flex; align-items: center; gap: 8px; }
  .dot { width: 8px; height: 8px; border-radius: 50%; flex: none; background: var(--ink-3); }
  .dot.ok { background: var(--positive); }
  .dot.slow { background: var(--caution); }
  .dot:is(.down, .restocking) { background: var(--negative); }
  .dot:is(.unknown, .error, .unchecked) { background: transparent; border: 1.5px solid var(--ink-3); }
  .bar { display: block; width: 72px; height: 20px; border-radius: 6px; background: var(--raised); }

  .use { display: inline-flex; align-items: center; gap: 4px; height: 28px; margin: -4px 0 0 -8px; padding: 0 6px 0 8px; border-radius: 8px; color: var(--ink); font-weight: 500; }
  .use :global(.icon) { color: var(--ink-3); transition: translate var(--t-1, 120ms); }
  .use:hover { background: var(--hover); }
  .use:hover :global(.icon) { translate: 2px 0; }
  .use.off { color: var(--ink-2); font-weight: 400; }
  @media (prefers-reduced-motion: reduce) { .use:hover :global(.icon) { translate: none; } }

  .err { display: flex; align-items: center; gap: 8px; color: var(--ink); }
  .err :global(.icon) { color: var(--negative); flex: none; }
  .remote-off { color: var(--negative); }
</style>
