<script lang="ts">
  // Settings > About: version, whether FFmpeg was found, and the licences of what ships in the window.
  import { onMount } from 'svelte';
  import { t } from '../../lib/i18n';
  import { Version, FFmpegFound, ReportIssue, ResetApp, OpenExternal } from '../../lib/api';
  import { WEBSITE_URL } from '../../lib/links';
  import Dialog from '../../components/ui/Dialog.svelte';
  import { toast } from '../../lib/toast';
  import Row from '../../components/settings/Row.svelte';
  import ImportPrompt from '../../components/import/ImportPrompt.svelte';
  import Switch from '../../components/ui/Switch.svelte';
  import { CATALOG } from '../../lib/settingsCatalog';
  import { update, aboutLine, checkNow } from '../../lib/update';
  import { go } from '../../lib/route';

  // Settings holds a snapshot of settings.json and saves it whole: after an import it must re-read the file,
  // or its next save writes the old values back over the imported ones.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  let { onimported = () => {}, prefs = null, saved = {}, set = () => {} }: { onimported?: () => void; prefs?: Record<string, any> | null; saved?: Record<string, number>; set?: (k: string, v: unknown) => void } = $props();
  const upRow = CATALOG.find((r) => r.key === 'check_updates')!;
  const line = $derived(aboutLine($update, Date.now()));
  const off = $derived($update?.state === 'off');
  const moving = $derived($update?.state === 'checking' || $update?.state === 'downloading');
  let importOpen = $state(false);
  // Reset Antra (owner 2026-12-31): clears what the app keeps here and restarts it fresh; the music folder stays
  let resetOpen = $state(false);
  let resetting = $state(false);
  async function reset() {
    resetting = true;
    try { await ResetApp(); } catch (e) { resetting = false; resetOpen = false; toast(t('settings.reset_failed', { why: String(e) }), { tone: 'error' }); }
  }

  let version = $state('');
  let ffmpeg = $state<boolean | null>(null);
  // Third item: the licence file bundled next to the font, shown inline (a link would navigate the webview away).
  const LICENCES: [string, string, string?][] = [
    ['Geist (typeface)', 'SIL Open Font License 1.1', '/fonts/OFL-Geist.txt'],
    ['Nunito (typeface)', 'SIL Open Font License 1.1', '/fonts/OFL-Nunito.txt'],
    ['OpenDyslexic (typeface)', 'CC BY 3.0, Abelardo Gonzalez; based on Bitstream Vera', '/fonts/LICENSE-OpenDyslexic.txt'],
    ['FFmpeg (audio build)', 'LGPL 2.1 or later; source: github.com/antraverse/FFmpeg-Audio', '/licenses/THIRD-PARTY.txt'],
    ['FFmpeg licence text', 'GNU LGPL 2.1', '/licenses/FFmpeg-COPYING.LGPLv2.1'],
    ['LAME (inside FFmpeg)', 'LGPL 2', '/licenses/LAME-COPYING'],
    ['Opus (inside FFmpeg)', 'BSD 3-clause', '/licenses/Opus-COPYING'],
    ['Chromaprint fpcalc', 'LGPL 2.1 or later; source: github.com/acoustid/chromaprint', '/licenses/THIRD-PARTY.txt'],
    ['Lucide icons', 'ISC'],
    ['Wails', 'MIT'],
    ['Svelte', 'MIT'],
  ];
  let texts = $state<Record<string, string>>({});
  function loadText(file: string) {
    if (texts[file] !== undefined) return;
    texts[file] = '';
    fetch(file).then((r) => (r.ok ? r.text() : '')).then((s) => (texts[file] = s)).catch(() => {});
  }
  onMount(() => {
    Version().then((v) => (version = v)).catch(() => {});
    FFmpegFound().then((f) => (ffmpeg = f)).catch(() => {});
  });
</script>

<div data-key="version"><Row label={t('settings.version')}><p class="t-14 num">{version}</p></Row></div>
<div data-key="website">
  <Row label={t('settings.website')} help={t('settings.website_help')}>
    <button class="btn imp" onclick={() => void OpenExternal(WEBSITE_URL).catch(() => {})}>antraverse.app</button>
  </Row>
</div>
<div class="jump" data-key="check_updates">
  <Row label={t('update.row')} help={t('update.row_help')} saved={saved.check_updates}>
    {#if prefs && !off}<Switch label={prefs.check_updates ? t('settings.on') : t('settings.off')} name={upRow.label} checked={!!prefs.check_updates} onchange={(v) => set('check_updates', v)} />{/if}
    <p class="t-14 ink-2" role="status">{t(line.key, line.vars)}</p>
    {#if !off}<button class="btn imp" disabled={moving} onclick={() => void checkNow()}>{t('update.check_now')}</button>{/if}
  </Row>
</div>
<div data-key="ffmpeg">
  <Row label={t('settings.ffmpeg')} help={t('settings.ffmpeg_help')}>
    <p class="t-14">{ffmpeg === null ? '' : ffmpeg ? t('settings.ffmpeg_yes') : t('settings.ffmpeg_no')}</p>
  </Row>
</div>
<div data-key="compare">
  <Row label={t('sources.compare.title')} help={t('sources.compare.about_help')}>
    <button class="btn imp" onclick={() => go('sources', 'compare')}>{t('sources.compare.open')}</button>
  </Row>
</div>
<div data-key="import">
  <Row label={t('settings.import')} help={t('settings.import_help')}>
    <button class="btn imp" onclick={() => (importOpen = true)}>{t('settings.import_button')}</button>
  </Row>
</div>
<ImportPrompt bind:open={importOpen} ondone={onimported} />
<div data-key="report">
  <Row label={t('settings.report')} help={t('settings.report_help')}>
    <button class="btn imp" onclick={() => void ReportIssue().catch(() => {})}>{t('settings.report_button')}</button>
  </Row>
</div>
<div data-key="reset">
  <Row label={t('settings.reset')} help={t('settings.reset_help')}>
    <button class="btn imp" onclick={() => (resetOpen = true)}>{t('settings.reset_button')}</button>
  </Row>
</div>
<Dialog bind:open={resetOpen} title={t('settings.reset_title')}>
  {t('settings.reset_confirm')}
  {#snippet actions()}<button class="btn quiet" data-initial disabled={resetting} onclick={() => (resetOpen = false)}>{t('settings.reset_cancel')}</button><button class="btn primary" disabled={resetting} onclick={() => void reset()}>{resetting ? t('settings.reset_working') : t('settings.reset_go')}</button>{/snippet}
</Dialog>
<div data-key="licences">
  <Row label={t('settings.licences')}>
    <dl class="t-14">{#each LICENCES as [name, lic, file] (name)}<dt>{name}</dt><dd class="ink-2">{#if file}<details ontoggle={(e) => (e.currentTarget as HTMLDetailsElement).open && loadText(file)}><summary>{lic}</summary><pre class="t-12 lic">{texts[file] ?? ''}</pre></details>{:else}{lic}{/if}</dd>{/each}</dl>
  </Row>
</div>

<style>
  .num { font-variant-numeric: tabular-nums; }
  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 6px 20px; margin: 0; }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .imp { align-self: flex-start; }
  summary { cursor: pointer; }
  .lic { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 240px; overflow: auto; margin: 8px 0 0; }
</style>
