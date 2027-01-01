import { Button } from "@heroui/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import PlayIcon from "~icons/gravity-ui/play";
import { userMessage } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { copyText } from "@/features/files/download";
import { openExternalPlayback } from "@/features/streams/api";
import { currentUserQueryOptions } from "@/auth/queries";
import { t } from "@/i18n";

export function ExternalPlaybackButton({ fileId }: { fileId: string }) {
  const queryClient = useQueryClient();
  const { data: user } = useQuery(currentUserQueryOptions());
  const open = useMutation({
    mutationFn: () => openExternalPlayback(fileId),
    onSuccess: async (link) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.externalPlaybackLinks });
      try {
        await copyText(link.url);
        toast.success(t("External playback link copied"), {
          description: link.unlimited
            ? t("No automatic expiry")
            : t("End it at any time from External playback."),
        });
      } catch (error) {
        toast.error(t("External playback is ready, but the link could not be copied"), {
          description: userMessage(error),
        });
      }
    },
    onError: (error) => {
      toast.error(t("External playback could not be started"), {
        description: userMessage(error),
      });
    },
  });

  if (!user?.capabilities.includes("system.manageUsers")) return null;

  return (
    <Button
      size="sm"
      variant="secondary"
      isPending={open.isPending}
      onPress={() => open.mutate()}
      aria-label={t("External playback")}
    >
      <PlayIcon className="size-4" />
      <span className="hidden sm:inline">{t("External playback")}</span>
    </Button>
  );
}
