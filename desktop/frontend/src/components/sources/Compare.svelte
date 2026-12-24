<script lang="ts">
  // Antra or Antra-GO? The README's agreed rows (lib/sources COMPARE_ROWS), side by side on a --surface panel, then the
  // plain "why it is faster" note and one link out to the full comparison. Same ink for both columns: no sales colour.
  import { t } from '../../lib/i18n';
  import { COMPARE_ROWS } from '../../lib/sources';
  import { COMPARE_URL } from '../../lib/links';
  import { OpenExternal } from '../../lib/api';
  import Icon from '../ui/Icon.svelte';

  let { headingId = 'compare-title' }: { headingId?: string } = $props();
</script>

<section class="compare" aria-labelledby={headingId}>
  <div class="intro">
    <h2 id={headingId} class="t-16" tabindex="-1">{t('sources.compare.title')}</h2>
    <p class="t-14 ink-2">{t('sources.compare.lead')}</p>
  </div>
  <table class="t-14">
    <caption class="sr-only">{t('sources.compare.caption')}</caption>
    <thead>
      <tr><td></td><th scope="col">{t('sources.compare.col_free')}</th><th scope="col">{t('sources.compare.col_go')}</th></tr>
    </thead>
    <tbody>
      {#each COMPARE_ROWS as r}
        <tr>
          <th scope="row" class="ink-2">{t(`sources.compare.${r}.label`)}</th>
          <td>{t(`sources.compare.${r}.free`)}</td>
          <td>{t(`sources.compare.${r}.go`)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
  <div class="why">
    <h3 class="t-14">{t('sources.compare.why_title')}</h3>
    <p class="t-14 ink-2">{t('sources.compare.why')}</p>
  </div>
  <button class="btn" onclick={() => void OpenExternal(COMPARE_URL).catch(() => {})}>
    {t('sources.compare.more')}<Icon name="arrow-up-right" size={14} />
  </button>
</section>

<style>
  .compare { display: flex; flex-direction: column; align-items: flex-start; gap: 20px; padding: 24px 28px 28px; border-radius: 20px; background: var(--surface); }
  .intro { display: flex; flex-direction: column; gap: 6px; max-width: 68ch; }
  h2 { font-weight: 600; outline: none; }
  h3 { font-weight: 500; }
  table { width: 100%; border-collapse: collapse; table-layout: fixed; }
  thead th { font-weight: 500; text-align: left; padding: 0 16px 10px 0; }
  thead td { width: 24%; }
  tbody tr { border-top: 1px solid var(--raised); }
  tbody th { font-weight: 400; text-align: left; padding: 12px 16px 12px 0; vertical-align: top; }
  tbody td { padding: 12px 16px 12px 0; vertical-align: top; }
  .why { display: flex; flex-direction: column; gap: 4px; max-width: 68ch; }
  @media (max-width: 720px) { thead td { width: 30%; } .compare { padding: 20px; } }
</style>
