/**
 * PWA installation state.
 *
 * Chromium only fires `beforeinstallprompt` on a secure context, so a phone
 * opening the LAN HTTP address still gets the manifest and an Add-to-Home-Screen
 * shortcut, while browsers that accept the HTTPS/localhost origin get the full
 * one-tap install prompt. The settings panel tells the truth for both cases.
 */
type InstallPromptEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed"; platform: string }>;
};

let deferredPrompt: InstallPromptEvent | null = null;
const listeners = new Set<() => void>();
let snapshot = { canPrompt: false, standalone: false, secure: false };

function notify() {
  snapshot = {
    canPrompt: deferredPrompt !== null,
    standalone: isStandaloneApp(),
    secure: typeof window !== "undefined" && window.isSecureContext,
  };
  for (const listener of listeners) listener();
}

if (typeof window !== "undefined") {
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    deferredPrompt = event as InstallPromptEvent;
    notify();
  });
  window.addEventListener("appinstalled", () => {
    deferredPrompt = null;
    notify();
  });
}

export function subscribeInstall(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function isStandaloneApp() {
  if (typeof window === "undefined") return false;
  return (
    window.matchMedia("(display-mode: standalone)").matches ||
    window.matchMedia("(display-mode: minimal-ui)").matches ||
    (window.navigator as Navigator & { standalone?: boolean }).standalone === true
  );
}

/** useSyncExternalStore requires a stable object until something changes. */
export function installSnapshot() {
  return snapshot;
}

export async function promptInstall() {
  if (!deferredPrompt) return false;
  await deferredPrompt.prompt();
  const choice = await deferredPrompt.userChoice;
  if (choice.outcome === "accepted") deferredPrompt = null;
  notify();
  return choice.outcome === "accepted";
}

if (typeof window !== "undefined") notify();
