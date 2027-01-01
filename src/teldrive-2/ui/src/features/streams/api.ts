import { queryOptions } from "@tanstack/react-query";
import { z } from "zod";
import { apiFetch } from "@/api/client";
import { invalidResponse } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { t } from "@/i18n";

const protocolSchema = z.enum(["http", "https"]);

const settingsSchema = z.object({
  defaultDurationSeconds: z.number(),
  protocol: protocolSchema,
  httpsAvailable: z.boolean(),
});

const linkSchema = z.object({
  fileId: z.string(),
  name: z.string(),
  url: z.string(),
  protocol: protocolSchema,
  code: z.string(),
  createdAt: z.string(),
  expiresAt: z.string().optional(),
  unlimited: z.boolean(),
});

const linksSchema = z.object({ items: z.array(linkSchema) });

export type StreamProtocol = z.infer<typeof protocolSchema>;
export type ExternalPlaybackSettings = z.infer<typeof settingsSchema>;
export type ExternalPlaybackLink = z.infer<typeof linkSchema>;

async function parseResponse<T>(response: Response, schema: z.ZodType<T>): Promise<T> {
  const payload: unknown = await response.json().catch(() => undefined);
  const parsed = schema.safeParse(payload);
  if (!parsed.success) throw invalidResponse(t("The external playback response is malformed."));
  return parsed.data;
}

export async function fetchExternalPlaybackSettings(): Promise<ExternalPlaybackSettings> {
  return parseResponse(await apiFetch("/external-playback/settings"), settingsSchema);
}

export async function updateExternalPlaybackSettings(settings: {
  defaultDurationSeconds: number;
  protocol: StreamProtocol;
}): Promise<ExternalPlaybackSettings> {
  return parseResponse(
    await apiFetch("/external-playback/settings", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(settings),
    }),
    settingsSchema,
  );
}

export async function fetchExternalPlaybackLinks(): Promise<ExternalPlaybackLink[]> {
  const response = await parseResponse(await apiFetch("/external-playback/links"), linksSchema);
  return response.items;
}

export async function openExternalPlayback(fileId: string): Promise<ExternalPlaybackLink> {
  return parseResponse(
    await apiFetch("/external-playback/links", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ fileId }),
    }),
    linkSchema,
  );
}

export async function extendExternalPlayback(
  fileId: string,
  extension: { durationSeconds?: number; unlimited?: boolean },
): Promise<ExternalPlaybackLink> {
  return parseResponse(
    await apiFetch(`/external-playback/links/${encodeURIComponent(fileId)}/extend`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(extension),
    }),
    linkSchema,
  );
}

export async function closeExternalPlayback(fileId: string): Promise<void> {
  const response = await apiFetch(`/external-playback/links/${encodeURIComponent(fileId)}`, {
    method: "DELETE",
  });
  if (!response.ok) throw invalidResponse(t("The external playback channel could not be closed."));
}

export async function closeAllExternalPlayback(): Promise<void> {
  const response = await apiFetch("/external-playback/links", { method: "DELETE" });
  if (!response.ok) throw invalidResponse(t("The external playback channels could not be closed."));
}

export function externalPlaybackSettingsQueryOptions() {
  return queryOptions({
    queryKey: queryKeys.externalPlaybackSettings,
    queryFn: fetchExternalPlaybackSettings,
  });
}

export function externalPlaybackLinksQueryOptions() {
  return queryOptions({
    queryKey: queryKeys.externalPlaybackLinks,
    queryFn: fetchExternalPlaybackLinks,
  });
}
