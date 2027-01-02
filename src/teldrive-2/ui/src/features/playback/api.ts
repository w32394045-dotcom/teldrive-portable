import { queryOptions } from "@tanstack/react-query";
import { z } from "zod";
import { apiFetch } from "@/api/client";
import { invalidResponse } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { t } from "@/i18n";

const settingsSchema = z.object({
  bufferBytes: z.number().int().positive(),
  minBufferBytes: z.number().int().positive(),
  maxBufferBytes: z.number().int().positive(),
  chunkBytes: z.number().int().positive(),
});

export type PlaybackSettings = z.infer<typeof settingsSchema>;

async function parseResponse(response: Response): Promise<PlaybackSettings> {
  const payload: unknown = await response.json().catch(() => undefined);
  const parsed = settingsSchema.safeParse(payload);
  if (!parsed.success) throw invalidResponse(t("The playback settings response is malformed."));
  return parsed.data;
}

export function playbackSettingsQueryOptions() {
  return queryOptions({
    queryKey: queryKeys.playbackSettings,
    queryFn: async () => parseResponse(await apiFetch("/playback/settings")),
  });
}

export async function updatePlaybackSettings(bufferBytes: number): Promise<PlaybackSettings> {
  return parseResponse(
    await apiFetch("/playback/settings", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ bufferBytes }),
    }),
  );
}
