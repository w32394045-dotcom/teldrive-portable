import { Button } from "@heroui/react";
import { t } from "@/i18n";
import DownloadIcon from "~icons/gravity-ui/arrow-down-to-line";
import CopyIcon from "~icons/gravity-ui/copy";
import CopyLinkIcon from "~icons/gravity-ui/copy-arrow-right";
import MoveIcon from "~icons/gravity-ui/folder-arrow-right";
import HardDriveIcon from "~icons/gravity-ui/hard-drive";
import LinkIcon from "~icons/gravity-ui/link";
import PencilIcon from "~icons/gravity-ui/pencil";
import PlayIcon from "~icons/gravity-ui/play";
import CutIcon from "~icons/gravity-ui/scissors";
import TrashIcon from "~icons/gravity-ui/trash-bin";
import CloseIcon from "~icons/gravity-ui/xmark";
import type { FileEntry } from "../../api/types";

export function FileSelectionToolbar({
  selectedFiles,
  pending,
  onCut,
  onCopy,
  onRename,
  onDuplicate,
  onShare,
  onExternalPlayback,
  onDownload,
  onSaveToComputer,
  onCopyDownloadLinks,
  onMove,
  onTrash,
  onClear,
}: {
  selectedFiles: FileEntry[];
  pending: boolean;
  onCut?: () => void;
  onCopy?: () => void;
  onRename?: () => void;
  onDuplicate?: () => void;
  onShare?: () => void;
  onExternalPlayback?: () => void;
  onDownload?: () => void;
  onSaveToComputer?: () => void;
  onCopyDownloadLinks?: () => void;
  onMove?: () => void;
  onTrash?: () => void;
  onClear?: () => void;
}) {
  if (selectedFiles.length === 0) return null;
  const selectedCount = selectedFiles.length;
  const singleSelectedFile = selectedCount === 1 ? selectedFiles[0] : undefined;
  const selectedOnlyFiles = selectedFiles.every((file) => file.kind === "file");

  return (
    <div className="pointer-events-none absolute inset-x-0 bottom-[calc(5.25rem+env(safe-area-inset-bottom))] z-30 flex justify-center px-3 lg:bottom-4">
      <fieldset
        aria-label={t("Selected file actions")}
        className="pointer-events-auto flex max-w-full flex-wrap items-center justify-center gap-1 overflow-hidden rounded-2xl border border-border bg-surface/95 p-1.5 shadow-xl backdrop-blur lg:flex-nowrap lg:gap-1.5 lg:rounded-full"
      >
        <span className="shrink-0 rounded-full bg-accent/10 px-2.5 py-1.5 text-xs font-medium text-accent lg:px-3 lg:py-2 lg:text-sm">
          {t("{{selectedCount}} selected", { selectedCount })}
        </span>
        {onCut ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Cut selected items")}
            isDisabled={pending}
            onPress={onCut}
          >
            <CutIcon className="size-4" />
          </Button>
        ) : null}
        {onCopy ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Copy selected items")}
            isDisabled={pending}
            onPress={onCopy}
          >
            <CopyIcon className="size-4" />
          </Button>
        ) : null}
        {singleSelectedFile && onRename ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Rename selected item")}
            isDisabled={pending}
            onPress={onRename}
          >
            <PencilIcon className="size-4" />
          </Button>
        ) : null}
        {singleSelectedFile && onDuplicate ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Duplicate selected item")}
            isDisabled={pending}
            onPress={onDuplicate}
          >
            <CopyIcon className="size-4" />
          </Button>
        ) : null}
        {singleSelectedFile && onShare ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Share selected item")}
            isDisabled={pending}
            onPress={onShare}
          >
            <LinkIcon className="size-4" />
          </Button>
        ) : null}
        {singleSelectedFile?.kind === "file" && onExternalPlayback ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("External playback")}
            isDisabled={pending}
            onPress={onExternalPlayback}
          >
            <PlayIcon className="size-4" />
          </Button>
        ) : null}
        {singleSelectedFile?.kind === "file" && onDownload ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Download selected file")}
            isDisabled={pending}
            onPress={onDownload}
          >
            <DownloadIcon className="size-4" />
          </Button>
        ) : null}
        {singleSelectedFile?.kind === "file" && onSaveToComputer ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Save selected file to this computer")}
            isDisabled={pending}
            onPress={onSaveToComputer}
          >
            <HardDriveIcon className="size-4" />
          </Button>
        ) : null}
        {selectedOnlyFiles && onCopyDownloadLinks ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={
              selectedCount === 1
                ? t("Copy selected file download link")
                : t("Copy selected files download links")
            }
            onPress={onCopyDownloadLinks}
            isDisabled={pending}
          >
            <CopyLinkIcon className="size-4" />
          </Button>
        ) : null}
        {onMove ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Move selected items")}
            isDisabled={pending}
            onPress={onMove}
          >
            <MoveIcon className="size-4" />
          </Button>
        ) : null}
        {onTrash ? (
          <Button
            isIconOnly
            size="sm"
            variant="danger"
            aria-label={t("Move selected items to trash")}
            isDisabled={pending}
            onPress={onTrash}
          >
            <TrashIcon className="size-4" />
          </Button>
        ) : null}
        {onClear ? (
          <Button
            isIconOnly
            size="sm"
            variant="ghost"
            aria-label={t("Clear selection")}
            isDisabled={pending}
            onPress={onClear}
          >
            <CloseIcon className="size-4" />
          </Button>
        ) : null}
      </fieldset>
    </div>
  );
}
