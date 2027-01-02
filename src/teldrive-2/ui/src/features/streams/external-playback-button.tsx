import { Button } from "@heroui/react";
import { useQuery } from "@tanstack/react-query";
import PlayIcon from "~icons/gravity-ui/play";
import { currentUserQueryOptions } from "@/auth/queries";
import { useOpenExternalPlayback } from "@/features/streams/use-open-external-playback";
import { t } from "@/i18n";

export function ExternalPlaybackButton({ fileId }: { fileId: string }) {
  const { data: user } = useQuery(currentUserQueryOptions());
  const open = useOpenExternalPlayback();

  if (!user?.capabilities.includes("system.manageUsers")) return null;

  return (
    <Button
      size="sm"
      variant="secondary"
      isPending={open.isPending}
      onPress={() => open.mutate(fileId)}
      aria-label={t("External playback")}
    >
      <PlayIcon className="size-4" />
      <span className="hidden sm:inline">{t("External playback")}</span>
    </Button>
  );
}
