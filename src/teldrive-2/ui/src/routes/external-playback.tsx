import { Spinner } from "@heroui/react";
import { createFileRoute } from "@tanstack/react-router";
import { ExternalPlaybackPage } from "@/features/streams/external-playback-page";

export const Route = createFileRoute("/external-playback")({
  validateSearch: (search: Record<string, unknown>): { qr?: string } => ({
    qr: typeof search.qr === "string" && search.qr ? search.qr : undefined,
  }),
  component: ExternalPlaybackPage,
  pendingComponent: () => (
    <div className="flex justify-center py-16">
      <Spinner size="lg" />
    </div>
  ),
});
