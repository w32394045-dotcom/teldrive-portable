import { Button, Spinner, Typography } from "@heroui/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { QRCodeSVG } from "qrcode.react";
import { useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";
import { userMessage } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { AppDialog } from "@/components/dialogs/app-dialog";
import { ConfirmDialog } from "@/components/dialogs/confirm-dialog";
import { EmptyState, Page, PageHeader } from "@/components/page";
import { copyText } from "@/features/files/download";
import {
  closeAllExternalPlayback,
  closeExternalPlayback,
  extendExternalPlayback,
  externalPlaybackLinksQueryOptions,
  type ExternalPlaybackLink,
} from "@/features/streams/api";
import { DurationFields } from "@/features/streams/duration-fields";
import {
  customDurationSeconds,
  DURATION_PRESETS,
  type DurationUnit,
  formatRemaining,
  presetLabel,
  splitDuration,
  validFiniteDuration,
} from "@/features/streams/durations";
import { t } from "@/i18n";

export function ExternalPlaybackPage() {
  const query = useQuery(externalPlaybackLinksQueryOptions());
  const refetchLinks = query.refetch;
  const queryClient = useQueryClient();
  const search = useSearch({ from: "/external-playback" });
  const navigate = useNavigate();
  const [now, setNow] = useState(() => Date.now());
  const [qrLink, setQrLink] = useState<ExternalPlaybackLink>();
  const [extendLink, setExtendLink] = useState<ExternalPlaybackLink>();
  const [closeTarget, setCloseTarget] = useState<ExternalPlaybackLink | "all" | null>(null);
  const handledQr = useRef<string | undefined>(undefined);

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  const links = useMemo(() => query.data ?? [], [query.data]);
  useEffect(() => {
    if (!search.qr) {
      handledQr.current = undefined;
      return;
    }
    if (handledQr.current === search.qr) return;
    const link = links.find((item) => item.fileId === search.qr);
    if (!link) return;
    handledQr.current = search.qr;
    setQrLink(link);
  }, [search.qr, links]);
  const expiredIds = links
    .filter((link) => link.expiresAt && Date.parse(link.expiresAt) <= now)
    .map((link) => link.fileId)
    .join(",");
  useEffect(() => {
    if (expiredIds) void refetchLinks();
  }, [expiredIds, refetchLinks]);

  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: queryKeys.externalPlaybackLinks });

  const closeOne = useMutation({
    mutationFn: (fileId: string) => closeExternalPlayback(fileId),
    onSuccess: async () => {
      setCloseTarget(null);
      await refresh();
    },
    onError: (error) => {
      toast.error(t("External playback could not be closed"), {
        description: userMessage(error),
      });
    },
  });

  const closeAll = useMutation({
    mutationFn: closeAllExternalPlayback,
    onSuccess: async () => {
      setCloseTarget(null);
      await refresh();
    },
    onError: (error) => {
      toast.error(t("External playback could not be closed"), {
        description: userMessage(error),
      });
    },
  });

  const copyLink = async (link: ExternalPlaybackLink) => {
    try {
      await copyText(link.url);
      toast.success(t("External playback link copied"));
    } catch (error) {
      toast.error(t("The link could not be copied"), { description: userMessage(error) });
    }
  };

  return (
    <Page>
      <PageHeader
        title={t("External playback")}
        description={t("Open these links in an external player while their channel is active.")}
        actions={
          links.length > 1 ? (
            <Button
              size="sm"
              variant="tertiary"
              onPress={() => setCloseTarget("all")}
            >
              {t("End all")}
            </Button>
          ) : undefined
        }
      />
      {query.isPending ? (
        <div className="flex justify-center py-16">
          <Spinner size="lg" />
        </div>
      ) : query.isError ? (
        <Typography.Paragraph className="py-12 text-center text-sm text-muted">
          {t("External playback links could not be loaded.")}
        </Typography.Paragraph>
      ) : links.length === 0 ? (
        <EmptyState
          title={t("No external playback links")}
          description={t("Open a video or audio preview and choose External playback to create one.")}
        />
      ) : (
        <div className="overflow-hidden rounded-2xl border border-border bg-surface">
          {links.map((link) => {
            const remaining = link.expiresAt
              ? Math.max(0, (Date.parse(link.expiresAt) - now) / 1000)
              : undefined;
            return (
              <div
                key={link.fileId}
                className="grid gap-3 border-b border-border px-4 py-4 last:border-b-0 sm:px-5 md:grid-cols-[minmax(0,1fr)_auto] md:items-center"
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <p className="min-w-0 truncate text-sm font-medium">{link.name}</p>
                    <span className="text-xs text-muted">
                      {link.unlimited
                        ? t("No automatic expiry")
                        : remaining !== undefined
                          ? t("{{time}} remaining", { time: formatRemaining(remaining) })
                          : t("Expired")}
                    </span>
                  </div>
                  <p className="mt-1 break-all font-mono text-[11px] leading-relaxed text-muted">
                    {link.url}
                  </p>
                  {link.expiresAt ? (
                    <p className="mt-1 text-[11px] text-muted">
                      {t("Expires {{time}}", { time: new Date(link.expiresAt).toLocaleString() })}
                    </p>
                  ) : null}
                </div>
                <div className="flex flex-wrap items-center gap-1.5 md:justify-end">
                  <Button size="sm" variant="secondary" onPress={() => void copyLink(link)}>
                    {t("Copy link")}
                  </Button>
                  <Button size="sm" variant="ghost" onPress={() => setQrLink(link)}>
                    {t("QR code")}
                  </Button>
                  {!link.unlimited ? (
                    <Button size="sm" variant="ghost" onPress={() => setExtendLink(link)}>
                      {t("Extend")}
                    </Button>
                  ) : null}
                  <Button
                    size="sm"
                    variant="ghost"
                    className="text-danger"
                    onPress={() => setCloseTarget(link)}
                  >
                    {t("End")}
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <AppDialog
        open={qrLink !== undefined}
        onOpenChange={(open) => {
          if (!open) {
            setQrLink(undefined);
            if (search.qr) {
              void navigate({
                to: "/external-playback",
                search: (previous) => ({ ...previous, qr: undefined }),
                replace: true,
              });
            }
          }
        }}
        title={qrLink?.name || t("External playback")}
        description={t("Scan this code or paste the link into an external player.")}
        className="sm:w-[min(92vw,26rem)]"
      >
        {qrLink ? (
          <div className="flex flex-col items-center gap-4">
            <div className="rounded-2xl bg-white p-3 shadow-lg shadow-black/10 ring-1 ring-black/5">
              <QRCodeSVG
                value={qrLink.url}
                size={220}
                level="M"
                bgColor="#ffffff"
                fgColor="#0f172a"
                title={t("External playback QR code")}
              />
            </div>
            <p className="w-full break-all rounded-xl border border-border bg-background/50 px-3 py-2 text-center font-mono text-[11px] leading-relaxed text-muted">
              {qrLink.url}
            </p>
            <Button variant="secondary" size="sm" onPress={() => void copyLink(qrLink)}>
              {t("Copy link")}
            </Button>
          </div>
        ) : null}
      </AppDialog>

      {extendLink ? (
        <ExtendDialog
          link={extendLink}
          onClose={() => setExtendLink(undefined)}
          onUpdated={async () => {
            setExtendLink(undefined);
            await refresh();
          }}
        />
      ) : null}

      <ConfirmDialog
        open={closeTarget !== null}
        onOpenChange={(open) => {
          if (!open && !closeOne.isPending && !closeAll.isPending) setCloseTarget(null);
        }}
        title={closeTarget === "all" ? t("End all external playback?") : t("End external playback?")}
        message={
          closeTarget === "all"
            ? t("All external players using these links will stop loading the file.")
            : t("The external player using this link will stop loading the file.")
        }
        confirmLabel={t("End")}
        isPending={closeOne.isPending || closeAll.isPending}
        onConfirm={() => {
          if (closeTarget === "all") closeAll.mutate();
          else if (closeTarget) closeOne.mutate(closeTarget.fileId);
        }}
      />
    </Page>
  );
}

function ExtendDialog({
  link,
  onClose,
  onUpdated,
}: {
  link: ExternalPlaybackLink;
  onClose: () => void;
  onUpdated: () => void | Promise<void>;
}) {
  const parts = splitDuration(
    link.expiresAt ? Math.max(60, (Date.parse(link.expiresAt) - Date.now()) / 1000) : 3600,
  );
  const [value, setValue] = useState(parts.value);
  const [unit, setUnit] = useState<DurationUnit>(parts.unit);
  const seconds = customDurationSeconds(value, unit);
  const extend = useMutation({
    mutationFn: (extension: { durationSeconds?: number; unlimited?: boolean }) =>
      extendExternalPlayback(link.fileId, extension),
    onSuccess: async () => {
      toast.success(t("External playback extended"));
      await onUpdated();
    },
    onError: (error) => {
      toast.error(t("External playback could not be extended"), {
        description: userMessage(error),
      });
    },
  });

  return (
    <AppDialog
      open
      onOpenChange={(open) => {
        if (!open && !extend.isPending) onClose();
      }}
      title={t("Extend external playback")}
      description={link.name}
      className="sm:w-[min(92vw,28rem)]"
      isDismissable={!extend.isPending}
    >
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {DURATION_PRESETS.map((preset) => (
            <Button
              key={preset}
              size="sm"
              variant="tertiary"
              isDisabled={extend.isPending}
              onPress={() => extend.mutate({ durationSeconds: preset })}
            >
              +{presetLabel(preset)}
            </Button>
          ))}
        </div>
        <div className="border-t border-border pt-4">
          <p className="mb-2 text-xs text-muted">{t("Extend by a custom amount")}</p>
          <DurationFields
            value={value}
            unit={unit}
            onValueChange={setValue}
            onUnitChange={setUnit}
          />
          <div className="mt-2 flex justify-end">
            <Button
              size="sm"
              variant="secondary"
              isDisabled={!validFiniteDuration(seconds) || extend.isPending}
              onPress={() => extend.mutate({ durationSeconds: seconds })}
            >
              {t("Extend")}
            </Button>
          </div>
        </div>
        <div className="border-t border-border pt-4">
          <Button
            size="sm"
            variant="ghost"
            isDisabled={extend.isPending}
            onPress={() => extend.mutate({ unlimited: true })}
          >
            {t("Never expire")}
          </Button>
        </div>
      </div>
    </AppDialog>
  );
}
