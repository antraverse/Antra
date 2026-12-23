// One preview <audio> for the whole app: starting a preview stops the one playing.
import { Playable } from './api'

let audio: HTMLAudioElement | null = null
export const player = $state({ url: '' })

// A preview the webview cannot decode (Linux WebKitGTK without the host's GStreamer MP3/AAC plugins,
// V301-LINUX-AUDIO) is asked once more from Go as WAV; a WAV that fails too ends the preview.
async function fallback() {
  const url = player.url
  if (!audio || !url || !audio.src.startsWith('https://')) { player.url = ''; return }
  let u = ''
  try { u = await Playable(url) } catch { u = '' }
  if (!u || player.url !== url) { if (player.url === url) player.url = ''; return }
  audio.src = u
  audio.play().catch(() => { if (player.url === url) player.url = '' })
}

export function togglePreview(url: string) {
  if (!url.toLowerCase().startsWith('https://')) return
  if (!audio) {
    audio = new Audio()
    audio.addEventListener('ended', () => { player.url = '' })
    audio.addEventListener('error', () => { void fallback() })
  }
  if (player.url === url) { audio.pause(); player.url = ''; return }
  audio.src = url
  player.url = url
  audio.play().catch((e) => { if (e?.name !== 'NotSupportedError') player.url = '' }) // NotSupported: the error event falls back
}

export function stopPreview() { audio?.pause(); player.url = '' }
