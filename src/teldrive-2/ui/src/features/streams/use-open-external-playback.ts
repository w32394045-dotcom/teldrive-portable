import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { userMessage } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { copyText } from "@/features/files/download";
import { openExternalPlayback } from "@/features/streams/api";
import { t } from "@/i18n";

/**
 * Creates (or reuses) a file's external playback link, copies its stable URL
 * and offers a direct shortcut to the QR code for that link.
 */
export function useOpenExternalPlayback() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: (fileId: string) => openExternalPlayback(fileId),
    onSuccess: async (link) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.externalPlaybackLinks });
      const showQr = () => {
        void navigate({ to: "/external-playback", search: { qr: link.fileId } });
      };
      try {
        await copyText(link.url);
        toast.success(t("External playback link copied"), {
          description: link.unlimited
            ? t("No automatic expiry")
            : t("End it at any time from External playback."),
          action: { label: t("QR code"), onClick: showQr },
        });
      } catch (error) {
        toast.error(t("External playback is ready, but the link could not be copied"), {
          description: userMessage(error),
          action: { label: t("QR code"), onClick: showQr },
        });
      }
    },
    onError: (error) => {
      toast.error(t("External playback could not be started"), {
        description: userMessage(error),
      });
    },
  });
}
