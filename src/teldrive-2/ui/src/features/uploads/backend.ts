import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { create } from "zustand";
import { z } from "zod";
import { apiFetch } from "@/api/client";
import { invalidResponse } from "@/api/errors";
import type { NameConflictPolicy } from "@/api/types";
import { t, tPlural } from "@/i18n";
import { getQueryClient } from "@/lib/queryClient";
import { invalidateFilesAfterUpload } from "./invalidation";
import type { UploadTask, UploadTaskStatus } from "./store";

const pickedSourceSchema = z.object({
  name: z.string(),
  kind: z.enum(["file", "folder"]),
  size: z.number().optional(),
});

const pickedUploadSchema = z.object({
  jobId: z.string(),
  batchId: z.string(),
  sources: z.array(pickedSourceSchema),
});

export type PickedSource = z.infer<typeof pickedSourceSchema>;
export type PickedUpload = z.infer<typeof pickedUploadSchema>;

const rawJobSchema = z
  .object({
    id: z.string(),
    status: z.string(),
    type: z.string(),
    args: z.record(z.string(), z.unknown()),
    output: z.record(z.string(), z.unknown()).optional(),
    message: z.string().optional(),
    errors: z.array(z.unknown()).optional(),
    createdAt: z.string().optional(),
  })
  .passthrough();

type RawJob = z.infer<typeof rawJobSchema>;

const jobPageSchema = z.object({ tasks: z.array(rawJobSchema) }).passthrough();

export type PickUploadInput = {
  kind: "files" | "folder";
  destination: string;
  parentId?: string;
  encryption: boolean;
  conflictPolicy: NameConflictPolicy;
  partSize: number;
  partConcurrency: number;
  randomPartSize: boolean;
  minPartSize: number;
  maxPartSize: number;
};

/** True only when this page is running on the computer that hosts Teldrive. */
export function isLocalMachineBrowser() {
  const host = window.location.hostname.toLowerCase();
  return host === "localhost" || host === "127.0.0.1" || host === "::1" || host === "[::1]";
}

/**
 * Asks the local service to show Windows' native picker and queue a durable
 * upload job. No file bytes and no filesystem paths travel through this call.
 */
export async function pickBackendUpload(input: PickUploadInput): Promise<PickedUpload> {
  const response = await apiFetch("/desktop/upload/pick", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  const parsed = pickedUploadSchema.safeParse(await response.json().catch(() => undefined));
  if (!parsed.success) throw invalidResponse(t("The upload response is malformed."));
  return parsed.data;
}

type PendingBatch = {
  batchId: string;
  jobId: string;
  batchName: string;
  sources: PickedSource[];
};

type BackendUploadState = {
  tasks: UploadTask[];
  pending: PendingBatch[];
  noteBatch: (picked: PickedUpload) => void;
};

const trackedJobIds = new Set<string>();
// A batch stays visible as a whole while any of its files is still active.
// Counting only completions this particular page happened to poll made the
// wall-clock slow path lose already-finished siblings after a reload or a
// throttled background tab: the folder stayed at e.g. 64/91 while 67 files
// were already published. Once a batch is visible every job in it is counted.
const visibleBatchIds = new Set<string>();
const hiddenJobIds = new Set<string>();
const seenCompletedJobIds = new Set<string>();
let completedBaselineReady = false;

function batchNameFor(sources: PickedSource[]) {
  if (sources.length === 1) return sources[0]?.name || t("Uploads");
  return tPlural("{{count}} files", sources.length);
}

function placeholderTasks(
  batch: PendingBatch,
  status: UploadTaskStatus = "queued",
  error?: string,
): UploadTask[] {
  return batch.sources.map((source, index) => ({
    id: `pending:${batch.batchId}:${index}`,
    batchId: batch.batchId,
    batchName: batch.batchName,
    name: source.name,
    size: source.size ?? 0,
    mimeType: source.kind === "folder" ? "inode/directory" : "application/octet-stream",
    modTime: 0,
    path: "/",
    relativePath: source.name,
    status,
    progress: 0,
    uploadedBytes: 0,
    error,
    createdAt: Date.now(),
    jobId: batch.jobId,
    backend: true,
  }));
}

export const useBackendUploadStore = create<BackendUploadState>((set) => ({
  tasks: [],
  pending: [],
  noteBatch(picked) {
    const batch: PendingBatch = {
      batchId: picked.batchId,
      jobId: picked.jobId,
      batchName: batchNameFor(picked.sources),
      sources: picked.sources,
    };
    const pending = [...useBackendUploadStore.getState().pending.filter((p) => p.batchId !== batch.batchId), batch];
    set((state) => ({
      pending,
      tasks: [
        ...state.tasks.filter((task) => task.batchId !== batch.batchId),
        ...placeholderTasks(batch),
      ],
    }));
  },
}));

async function fetchUploadJobs(): Promise<RawJob[]> {
  const response = await apiFetch("/v1/jobs?limit=200&queue=uploads");
  const parsed = jobPageSchema.safeParse(await response.json().catch(() => undefined));
  if (!parsed.success) throw invalidResponse(t("The upload response is malformed."));
  return parsed.data.tasks.filter(
    (job) => job.type === "teldrive_upload_source" || job.type === "teldrive_upload_batch",
  );
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function stringValue(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function numberValue(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

function baseName(path: string) {
  return path.split("/").filter(Boolean).pop() || "";
}

function lastJobError(job: RawJob) {
  const errors = Array.isArray(job.errors) ? job.errors : [];
  for (let index = errors.length - 1; index >= 0; index--) {
    const entry = asRecord(errors[index]);
    const message = stringValue(entry.error) || stringValue(entry.message);
    if (message) return message;
  }
  return stringValue(job.message) || t("Upload failed");
}

function taskFromSourceJob(job: RawJob, batchName: string): UploadTask {
  const args = job.args;
  const source = asRecord(args.source);
  const relativePath = stringValue(source.destination_path) || stringValue(source.location);
  const size = numberValue(source.size) ?? 0;
  const output = asRecord(job.output);
  const stage = stringValue(output.stage);
  let status: UploadTaskStatus = "queued";
  let progress = 0;
  let uploadedBytes = 0;
  let error: string | undefined;

  if (job.status === "running") {
    status = "running";
    const reportedProgress = numberValue(output.progress);
    const reportedBytes = numberValue(output.uploadedBytes);
    uploadedBytes = reportedBytes ?? 0;
    progress = reportedProgress ?? (size > 0 ? Math.min(100, (uploadedBytes / size) * 100) : 0);
  } else if (job.status === "completed") {
    status = "completed";
    progress = 100;
    uploadedBytes = size;
  } else if (job.status === "cancelled") {
    status = "cancelled";
  } else if (job.status === "discarded") {
    status = "failed";
    error = lastJobError(job);
  } else if (job.status === "retryable") {
    status = "queued";
    error = lastJobError(job);
  }
  if (stage === "completed" && job.status !== "discarded") {
    status = "completed";
    progress = 100;
    uploadedBytes = size;
  }
  const fileId = stringValue(output.fileId) || undefined;
  const createdAt = Date.parse(job.createdAt ?? "") || Date.now();
  return {
    id: `job:${job.id}`,
    jobId: job.id,
    backend: true,
    batchId: stringValue(args.batch_id),
    batchName: batchName || t("Uploads"),
    name: baseName(relativePath) || t("Uploads"),
    size,
    mimeType: stringValue(source.mime_type) || "application/octet-stream",
    modTime: 0,
    path: "/",
    relativePath,
    status,
    progress: Math.max(0, Math.min(100, Math.round(progress))),
    uploadedBytes: Math.min(size || uploadedBytes, uploadedBytes),
    fileId,
    error,
    createdAt,
  };
}

function syncBackendJobs(jobs: RawJob[]) {
  const state = useBackendUploadStore.getState();
  const pendingBatches = new Map(state.pending.map((batch) => [batch.batchId, batch]));
  const batchJobs = new Map<string, RawJob>();
  const batchNames = new Map<string, string>();
  for (const job of jobs) {
    if (job.type !== "teldrive_upload_batch") continue;
    const batchId = stringValue(job.args.batch_id);
    if (!batchId) continue;
    batchJobs.set(batchId, job);
    const sources = Array.isArray(job.args.sources) ? job.args.sources : [];
    const names = sources.map((item) => {
      const source = asRecord(item);
      return baseName(stringValue(source.destination_path) || stringValue(source.path));
    });
    if (names.length === 1 && names[0]) batchNames.set(batchId, names[0]);
    else if (names.length > 1) batchNames.set(batchId, tPlural("{{count}} files", names.length));
  }

  const firstPoll = !completedBaselineReady;
  const newlyCompleted = new Set<string>();
  let shouldInvalidate = false;
  for (const job of jobs) {
    if (job.type !== "teldrive_upload_source" || job.status !== "completed") continue;
    const batchId = stringValue(job.args.batch_id);
    if (seenCompletedJobIds.has(job.id)) continue;
    seenCompletedJobIds.add(job.id);
    if (!firstPoll || pendingBatches.has(batchId)) {
      newlyCompleted.add(job.id);
      shouldInvalidate = true;
    }
  }
  completedBaselineReady = true;

  const activeStates = new Set(["available", "pending", "scheduled", "retryable", "running"]);
  const sourceBatches = new Set<string>();
  for (const job of jobs) {
    if (job.type !== "teldrive_upload_source") continue;
    const batchId = stringValue(job.args.batch_id);
    if (batchId) sourceBatches.add(batchId);
    const active = activeStates.has(job.status);
    if (active && batchId) visibleBatchIds.add(batchId);
    if (job.status === "completed" && newlyCompleted.has(job.id) && batchId) {
      visibleBatchIds.add(batchId);
    }
  }
  for (const batch of state.pending) {
    if (sourceBatches.has(batch.batchId)) visibleBatchIds.add(batch.batchId);
  }

  const tasks: UploadTask[] = [];
  for (const job of jobs) {
    if (job.type !== "teldrive_upload_source") continue;
    const batchId = stringValue(job.args.batch_id);
    const active = activeStates.has(job.status);
    if (active) trackedJobIds.add(job.id);
    const showTerminal =
      (job.status === "completed" || job.status === "cancelled" || job.status === "discarded") &&
      trackedJobIds.has(job.id);
    const batchVisible = batchId !== "" && visibleBatchIds.has(batchId);
    if ((!active && !batchVisible && !showTerminal) || hiddenJobIds.has(job.id)) continue;
    const batchName = batchNames.get(batchId) || t("Uploads");
    tasks.push(taskFromSourceJob(job, batchName));
  }

  const nextPending: PendingBatch[] = [];
  for (const batch of state.pending) {
    if (sourceBatches.has(batch.batchId)) continue;
    const batchJob = batchJobs.get(batch.batchId);
    const batchStatus = batchJob?.status;
    if (batchStatus === "cancelled" || batchStatus === "completed") continue;
    if (hiddenJobIds.has(batch.jobId)) continue;
    nextPending.push(batch);
    if (batchStatus === "discarded" || batchStatus === "retryable") {
      tasks.push(
        ...placeholderTasks(
          batch,
          batchStatus === "discarded" ? "failed" : "queued",
          batchJob ? lastJobError(batchJob) : undefined,
        ),
      );
    } else {
      tasks.push(...placeholderTasks(batch));
    }
  }
  useBackendUploadStore.setState({ tasks, pending: nextPending });
  if (shouldInvalidate) void invalidateFilesAfterUpload();
}

/** Polls durable server uploads while the user is signed in. */
export function useBackendUploadSync(enabled: boolean) {
  const query = useQuery({
    queryKey: ["backend-upload-jobs"],
    queryFn: fetchUploadJobs,
    enabled,
    staleTime: 0,
    retry: false,
    refetchInterval: enabled ? 1200 : false,
    refetchOnWindowFocus: true,
  });
  useEffect(() => {
    if (query.data) syncBackendJobs(query.data);
  }, [query.data]);
}

function refreshUploadJobs() {
  return getQueryClient().invalidateQueries({ queryKey: ["backend-upload-jobs"] });
}

export async function cancelBackendUpload(jobId: string) {
  await apiFetch(`/v1/jobs/${encodeURIComponent(jobId)}/cancel`, { method: "POST" });
  await refreshUploadJobs();
}

export async function retryBackendUpload(jobId: string) {
  hiddenJobIds.delete(jobId);
  trackedJobIds.add(jobId);
  useBackendUploadStore.setState((state) => ({
    tasks: state.tasks.map((task) => (task.jobId === jobId ? { ...task, status: "queued", error: undefined } : task)),
  }));
  await apiFetch(`/v1/jobs/${encodeURIComponent(jobId)}/retry`, { method: "POST" });
  await refreshUploadJobs();
}

export function removeBackendUpload(task: UploadTask) {
  if (task.jobId) hiddenJobIds.add(task.jobId);
  useBackendUploadStore.setState((state) => ({
    tasks: state.tasks.filter((item) => item.id !== task.id),
  }));
}

export function clearCompletedBackendUploads() {
  useBackendUploadStore.setState((state) => {
    for (const task of state.tasks) {
      if ((task.status === "completed" || task.status === "cancelled") && task.jobId) {
        hiddenJobIds.add(task.jobId);
      }
    }
    return {
      tasks: state.tasks.filter((task) => task.status !== "completed" && task.status !== "cancelled"),
    };
  });
}
