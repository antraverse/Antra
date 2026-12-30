// Window chrome for the title strip (from Antra-GO's lib/api/window.ts), behind the same single door as the bindings.
import { WindowMinimise, WindowToggleMaximise, WindowIsMaximised, Quit, Environment } from './index';

// The app draws its own window chrome on Windows only (main.go frameless(): hidden-inset native bar on macOS, where the
// strip leaves room for the traffic lights; the window manager's own bar on Linux). Keep in step with main.go.
export const FRAMELESS = true;
/** Whether the strip draws minimise / maximise / close on this OS (only Windows is frameless). */
export const ownButtons = (os: string): boolean => FRAMELESS && os === 'windows';

const safe = <T>(f: () => T, d: T): T => { try { return f(); } catch { return d; } };

export const minimise = () => safe(() => WindowMinimise(), undefined);
export const toggleMaximise = () => safe(() => WindowToggleMaximise(), undefined);
export const isMaximised = () => Promise.resolve(safe<Promise<boolean> | boolean>(() => WindowIsMaximised(), false)).catch(() => false);
export const quit = () => safe(() => Quit(), undefined);
/** 'windows' | 'darwin' | 'linux'; macOS keeps its own traffic lights, so the strip leaves room instead of drawing buttons. */
export async function platform(): Promise<string> {
  try { return (await Environment()).platform; } catch { return /Mac/.test(navigator.userAgent) ? 'darwin' : 'windows'; }
}
