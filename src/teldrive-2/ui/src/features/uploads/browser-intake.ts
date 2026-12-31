import {
  type DirectoryDropItem,
  type DropItem,
  isDirectoryDropItem,
  isFileDropItem,
} from "react-aria-components";

export type BrowserUploadBatch = {
  files: File[];
  relativePaths: string[];
};

function emptyBatch(): BrowserUploadBatch {
  return { files: [], relativePaths: [] };
}

async function collectDropDirectory(
  entry: DirectoryDropItem,
  prefix: string,
  batch: BrowserUploadBatch,
) {
  for await (const child of entry.getEntries()) {
    if (isDirectoryDropItem(child)) {
      await collectDropDirectory(child, `${prefix}${child.name}/`, batch);
    } else if (isFileDropItem(child)) {
      const file = await child.getFile();
      batch.files.push(file);
      batch.relativePaths.push(`${prefix}${child.name || file.name}`);
    }
  }
}

/** Expands dropped files and folders into files retaining their relative paths. */
export async function filesFromDropItems(items: DropItem[]): Promise<BrowserUploadBatch> {
  const batch = emptyBatch();
  for (const item of items) {
    if (isDirectoryDropItem(item)) {
      await collectDropDirectory(item, `${item.name}/`, batch);
    } else if (isFileDropItem(item)) {
      const file = await item.getFile();
      batch.files.push(file);
      batch.relativePaths.push(item.name || file.name);
    }
  }
  return batch;
}

function fileFromEntry(entry: FileSystemFileEntry) {
  return new Promise<File>((resolve, reject) => {
    entry.file(resolve, reject);
  });
}

async function readAllDirectoryEntries(reader: FileSystemDirectoryReader) {
  const entries: FileSystemEntry[] = [];
  for (;;) {
    const page = await new Promise<FileSystemEntry[]>((resolve, reject) => {
      reader.readEntries(resolve, reject);
    });
    if (page.length === 0) return entries;
    entries.push(...page);
  }
}

async function collectClipboardEntry(
  entry: FileSystemEntry,
  prefix: string,
  batch: BrowserUploadBatch,
) {
  if (entry.isFile) {
    const file = await fileFromEntry(entry as FileSystemFileEntry);
    batch.files.push(file);
    batch.relativePaths.push(`${prefix}${entry.name || file.name}`);
    return;
  }
  if (!entry.isDirectory) return;
  const reader = (entry as FileSystemDirectoryEntry).createReader();
  const children = await readAllDirectoryEntries(reader);
  const nextPrefix = `${prefix}${entry.name}/`;
  for (const child of children) {
    await collectClipboardEntry(child, nextPrefix, batch);
  }
}

function extensionForMime(mime: string) {
  switch (mime.toLowerCase()) {
    case "image/jpeg":
      return "jpg";
    case "image/webp":
      return "webp";
    case "image/gif":
      return "gif";
    case "image/bmp":
      return "bmp";
    case "image/svg+xml":
      return "svg";
    default:
      return "png";
  }
}

function clipboardImageName(file: File) {
  const stamp = new Date()
    .toISOString()
    .replace(/\.\d+Z$/, "")
    .replace(/[-:T]/g, "")
    .slice(0, 14);
  return `clipboard-${stamp}.${extensionForMime(file.type)}`;
}

/** Files and images currently on the OS clipboard, with folder structure. */
export async function filesFromClipboard(
  clipboard: DataTransfer | null | undefined,
): Promise<BrowserUploadBatch> {
  const batch = emptyBatch();
  if (!clipboard) return batch;
  let sawEntries = false;
  for (const item of Array.from(clipboard.items ?? [])) {
    if (item.kind !== "file") continue;
    let entry: FileSystemEntry | null = null;
    try {
      entry = item.webkitGetAsEntry?.() ?? null;
    } catch {
      entry = null;
    }
    if (entry) {
      sawEntries = true;
      try {
        await collectClipboardEntry(entry, "", batch);
        continue;
      } catch {
        // Some virtual clipboard files expose an entry but cannot be read
        // through it; fall through to the plain File list below.
      }
    }
    const file = item.getAsFile();
    if (file) {
      batch.files.push(file);
      batch.relativePaths.push(file.name);
    }
  }
  if (!sawEntries || batch.files.length === 0) {
    for (const file of Array.from(clipboard.files ?? [])) {
      if (batch.files.includes(file)) continue;
      batch.files.push(file);
      batch.relativePaths.push(file.name);
    }
  }
  for (let index = 0; index < batch.files.length; index++) {
    if (!batch.relativePaths[index]?.trim()) {
      batch.relativePaths[index] = clipboardImageName(batch.files[index]);
    }
  }
  return batch;
}
