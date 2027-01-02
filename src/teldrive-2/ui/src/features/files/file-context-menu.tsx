import { useEffect, useRef } from "react";
import type { FileEntry } from "@/api/types";
import { t } from "@/i18n";
import PlayIcon from "~icons/gravity-ui/play";

export type FileContextMenuState = {
  file: FileEntry;
  x: number;
  y: number;
};

export function FileContextMenu({
  menu,
  pending,
  onExternalPlayback,
  onClose,
}: {
  menu: FileContextMenuState;
  pending: boolean;
  onExternalPlayback: () => void;
  onClose: () => void;
}) {
  const menuRef = useRef<HTMLDivElement>(null);
  const actionRef = useRef<HTMLButtonElement>(null);
  const left = Math.max(8, Math.min(menu.x, window.innerWidth - 232));
  const top = Math.max(8, Math.min(menu.y, window.innerHeight - 104));

  useEffect(() => {
    actionRef.current?.focus();
    const closeOutside = (event: PointerEvent) => {
      if (!menuRef.current?.contains(event.target as Node)) onClose();
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("pointerdown", closeOutside);
    window.addEventListener("keydown", closeOnEscape);
    window.addEventListener("resize", onClose);
    window.addEventListener("scroll", onClose, true);
    return () => {
      window.removeEventListener("pointerdown", closeOutside);
      window.removeEventListener("keydown", closeOnEscape);
      window.removeEventListener("resize", onClose);
      window.removeEventListener("scroll", onClose, true);
    };
  }, [onClose]);

  return (
    <div
      ref={menuRef}
      role="menu"
      aria-label={t("File actions")}
      className="fixed z-50 min-w-52 rounded-2xl border border-border bg-surface p-1.5 shadow-xl"
      style={{ left, top }}
      onContextMenu={(event) => event.preventDefault()}
    >
      <p className="truncate px-2.5 py-1.5 text-xs font-medium text-muted" title={menu.file.name}>
        {menu.file.name}
      </p>
      <button
        ref={actionRef}
        type="button"
        role="menuitem"
        disabled={pending}
        className="flex w-full items-center gap-2 rounded-xl px-2.5 py-2 text-left text-sm text-foreground outline-none hover:bg-default/40 focus-visible:bg-default/40 disabled:pointer-events-none disabled:opacity-50"
        onClick={onExternalPlayback}
      >
        <PlayIcon className="size-4" />
        <span>{t("External playback")}</span>
      </button>
    </div>
  );
}
