import type { FileEntry } from "@/api/types";
import { previewMedia } from "@/features/files/preview-support";

/** Files that can be handed to an external player from the file list. */
export function isExternalPlayableFile(file: FileEntry) {
  if (file.kind !== "file" || file.status !== "active") return false;
  const media = previewMedia(file);
  return media?.kind === "video" || media?.kind === "audio";
}
