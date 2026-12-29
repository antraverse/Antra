<script lang="ts">
  // F6: what the signed remote config says to everyone (Go RemoteConfig): an update the free lane needs (new
  // downloads are refused until then), a newer version it suggests, and a notice, dismissible per id.
  import { onMount } from 'svelte';
  import { RemoteConfig, OpenExternal } from '../lib/api';
  import { go } from '../lib/route';
  import { t } from '../lib/i18n';
  import Icon from './ui/Icon.svelte';

  type Info = { notice: { id: string; level: string; text: string; url: string } | null; update_required: boolean; recommended: string; update_message: string };
  const KEY = 'antra.free.notice.dismissed';
  let info = $state<Info | null>(null);
  let gone = $state<string>('');
  onMount(() => {
    try { gone = localStorage.getItem(KEY) ?? ''; } catch { /* private mode */ }
    RemoteConfig().then((r) => (info = r as Info)).catch(() => {});
  });
  function dismiss(id: string) { gone = id; try { localStorage.setItem(KEY, id); } catch { /* not kept */ } }
</script>

{#if info?.update_required || info?.recommended}
  <div class="rn" class:warn={info.update_required} role={info.update_required ? 'alert' : 'status'}>
    <Icon name="alert-triangle" size={16} />
    <p class="t-14">{info.update_required ? t('downloads.remote.update_required', { msg: info.update_message }) : t('downloads.remote.update_soft', { version: info.recommended, msg: info.update_message })}</p>
    <button class="btn" onclick={() => go('settings', 'about')}>{t('downloads.remote.update')}</button>
  </div>
{/if}
{#if info?.notice && info.notice.id !== gone}
  <div class="rn" class:warn={info.notice.level === 'warn'} role="status">
    <Icon name="info" size={16} />
    <p class="t-14">{info.notice.text}</p>
    {#if info.notice.url}<button class="btn quiet" onclick={() => void OpenExternal(info!.notice!.url).catch(() => {})}>{t('downloads.remote.more')}</button>{/if}
    <button class="btn quiet" onclick={() => dismiss(info!.notice!.id)}>{t('downloads.remote.dismiss')}</button>
  </div>
{/if}

<style>
  .rn { display: flex; align-items: center; gap: 12px; padding: 10px 14px; border-radius: 14px; background: var(--raised); margin: 0 0 12px; }
  .rn p { flex: 1; margin: 0; }
  .rn.warn { color: var(--negative); }
</style>
