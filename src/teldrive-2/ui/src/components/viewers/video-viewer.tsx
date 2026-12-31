import { VideoPlayer } from "@vplayer/react";
import "@vplayer/react/player.css";
import { cn } from "@heroui/react";
import { useEffect, useRef, useState } from "react";
import type { FileEntry } from "@/api/types";
import { previewMedia } from "@/features/files/preview-support";
import { t } from "@/i18n";

function useMatches(query: string) {
  const [matches, setMatches] = useState(() =>
    typeof window === "undefined" ? false : window.matchMedia(query).matches,
  );
  useEffect(() => {
    const media = window.matchMedia(query);
    const update = () => setMatches(media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, [query]);
  return matches;
}

function releaseVideo(root: HTMLDivElement | null) {
  const video = root?.querySelector("video");
  if (!video) return;
  video.pause();
  video.removeAttribute("src");
  video.load();
}

export function VideoViewer({ file, url }: { file: FileEntry; url: string }) {
  const mobile = useMatches("(max-width: 1023px), (pointer: coarse)");
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const root = rootRef.current;
    return () => releaseVideo(root);
  }, [mobile]);

  if (mobile) return <MobileVideoViewer file={file} url={url} />;

  return (
    <div ref={rootRef} className="flex h-full w-full items-center justify-center bg-black">
      <div className="w-full max-w-384">
        <VideoPlayer
          src={url}
          type={previewMedia(file)?.type || file.mimeType}
          title={file.name}
          autoPlay
          defaultHotkeys
          persistPreferences
          className="w-full"
        />
      </div>
    </div>
  );
}

type LockableOrientation = ScreenOrientation & {
  lock?: (orientation: "landscape" | "portrait" | "any") => Promise<void>;
  unlock?: () => void;
};

/**
 * The phone player uses the browser's native media controls, which already
 * support AirPlay/Cast, subtitles, playback speed, scrubbing and picture-in-
 * picture. Added on top are one-tap full screen and an orientation switch:
 * Android/Chrome locks the real screen orientation, while browsers without the
 * Screen Orientation API get a rotated stage that uses the whole display.
 */
function MobileVideoViewer({ file, url }: { file: FileEntry; url: string }) {
  const shellRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const [fullscreen, setFullscreen] = useState(false);
  const [landscape, setLandscape] = useState(() => window.innerWidth > window.innerHeight);
  const [fallbackLandscape, setFallbackLandscape] = useState(false);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const syncViewport = () => {
      setFullscreen(Boolean(document.fullscreenElement));
      setLandscape(window.innerWidth > window.innerHeight);
    };
    const unfullscreen = () => {
      if (!document.fullscreenElement) {
        setFallbackLandscape(false);
        try {
          (window.screen.orientation as LockableOrientation | undefined)?.unlock?.();
        } catch {
          // Orientation unlock is best-effort.
        }
      }
      syncViewport();
    };
    window.addEventListener("resize", syncViewport);
    window.addEventListener("orientationchange", syncViewport);
    document.addEventListener("fullscreenchange", unfullscreen);
    return () => {
      window.removeEventListener("resize", syncViewport);
      window.removeEventListener("orientationchange", syncViewport);
      document.removeEventListener("fullscreenchange", unfullscreen);
      try {
        (window.screen.orientation as LockableOrientation | undefined)?.unlock?.();
      } catch {
        // Ignore.
      }
      releaseVideo(shellRef.current);
    };
  }, []);

  const toggleFullscreen = async () => {
    const shell = shellRef.current;
    if (!shell) return;
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
      else await shell.requestFullscreen();
    } catch {
      // Fullscreen can be refused by an embedded browser; the page still plays.
    }
  };

  const rotate = async (target: "landscape" | "portrait") => {
    const shell = shellRef.current;
    if (!shell) {
      return;
    }
    if (!document.fullscreenElement) {
      try {
        await shell.requestFullscreen();
      } catch {
        // Continue with the fallback stage below.
      }
    }
    try {
      const orientation = window.screen.orientation as LockableOrientation | undefined;
      if (!orientation?.lock) throw new Error("orientation lock unavailable");
      await orientation.lock(target);
      setFallbackLandscape(false);
      setLandscape(target === "landscape");
    } catch {
      if (target === "portrait") {
        setFallbackLandscape(false);
      } else {
        // A device that is already physically landscape needs no fake rotation.
        setFallbackLandscape(window.innerWidth <= window.innerHeight);
      }
    }
  };

  const isLandscape = fallbackLandscape || landscape;

  return (
    <div
      ref={shellRef}
      className={cn(
        "relative flex h-full w-full items-center justify-center overflow-hidden bg-black",
        fallbackLandscape && "fixed inset-0 z-[1000]",
      )}
    >
      <div
        className={cn(
          "flex items-center justify-center",
          fallbackLandscape
            ? "fixed left-1/2 top-1/2 h-[100vw] w-[100dvh] -translate-x-1/2 -translate-y-1/2 rotate-90"
            : "h-full w-full",
        )}
      >
        {/* biome-ignore lint/a11y/useMediaCaption: user-provided video has no separate caption track */}
        <video
          ref={videoRef}
          src={url}
          controls
          autoPlay
          playsInline
          preload="metadata"
          className="h-full w-full bg-black object-contain"
          onError={() => setFailed(true)}
          aria-label={file.name}
        />
      </div>
      {failed ? (
        <div className="pointer-events-none absolute inset-0 grid place-items-center bg-black/80 px-6 text-center text-sm text-white">
          {t("This video could not be played on this device.")}
        </div>
      ) : null}
      <div className="absolute right-2.5 top-2.5 z-[1001] flex items-center gap-1.5">
        <button
          type="button"
          onClick={() => void rotate(isLandscape ? "portrait" : "landscape")}
          className="rounded-full border border-white/20 bg-black/60 px-3 py-1.5 text-xs font-medium text-white backdrop-blur active:scale-95"
          aria-label={isLandscape ? t("Switch to portrait") : t("Switch to landscape")}
        >
          {isLandscape ? t("Portrait") : t("Landscape")}
        </button>
        <button
          type="button"
          onClick={() => void toggleFullscreen()}
          className="rounded-full border border-white/20 bg-black/60 px-3 py-1.5 text-xs font-medium text-white backdrop-blur active:scale-95"
          aria-label={fullscreen ? t("Exit full screen") : t("Full screen")}
        >
          {fullscreen ? t("Exit") : t("Full screen")}
        </button>
      </div>
    </div>
  );
}
