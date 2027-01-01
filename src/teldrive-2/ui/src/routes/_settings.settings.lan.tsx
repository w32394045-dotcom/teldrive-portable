import { Button, Chip, Label, Spinner, Switch, Typography } from "@heroui/react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { QRCodeSVG } from "qrcode.react";
import { toast } from "sonner";
import { userMessage } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { SettingsPageHeader, SettingsRow, SettingsSection } from "@/components/settings-layout";
import { copyText } from "@/features/files/download";
import {
  decideDevice,
  type LanDevice,
  lanQueryOptions,
  setNetworkEnabled,
} from "@/features/lan/config";
import { systemStatusQueryOptions } from "@/features/system/status";
import { t } from "@/i18n";
import { getQueryClient } from "@/lib/queryClient";

export const Route = createFileRoute("/_settings/settings/lan")({
  component: LanSettings,
  pendingComponent: () => (
    <div className="flex justify-center py-16">
      <Spinner size="lg" />
    </div>
  ),
});

function LanSettings() {
  const status = useQuery(lanQueryOptions());
  const where = useQuery(systemStatusQueryOptions());

  const networkUrl = where.data?.networkUrl ?? "";
  const pwaUrl = where.data?.pwaUrl ?? "";
  const setupUrl = networkUrl ? `${networkUrl}api/lan/setup` : "";
  const listening = where.data?.boundToNetwork ?? false;

  const copyValue = async (value: string) => {
    try {
      await copyText(value);
      toast.success(t("Address copied"));
    } catch {
      // An insecure context or a denied permission; the address is still on
      // screen and can be selected by hand.
      toast.error(t("The address could not be copied"));
    }
  };

  const onSaved = (saved: Awaited<ReturnType<typeof decideDevice>>) => {
    getQueryClient().setQueryData(queryKeys.lanAccess, saved);
  };

  const network = useMutation({
    mutationFn: setNetworkEnabled,
    onSuccess: (saved) => {
      onSaved(saved);
      toast.success(
        saved.restartRequired
          ? t("Saved. Restart the service for it to take effect.")
          : t("Network access updated"),
      );
    },
    onError: (error) => {
      toast.error(t("Network access could not be changed"), { description: userMessage(error) });
    },
  });

  const decide = useMutation({
    mutationFn: ({ id, action }: { id: string; action: "approve" | "deny" | "forget" }) =>
      decideDevice(id, action),
    onSuccess: (_saved, variables) => {
      onSaved(_saved);
      toast.success(
        variables.action === "approve"
          ? t("Device approved")
          : variables.action === "deny"
            ? t("Device refused")
            : t("Device forgotten"),
      );
    },
    onError: (error) => {
      toast.error(t("The decision could not be saved"), { description: userMessage(error) });
    },
  });

  const current = status.data;
  const enabled = current?.networkEnabled ?? false;
  const busy = status.isPending || network.isPending || decide.isPending;
  const pending = current?.pending ?? [];
  const decided = (current?.devices ?? []).filter((device) => device.state !== "pending");

  return (
    <>
      <SettingsPageHeader
        title={t("Local network access")}
        description={t(
          "By default this drive is reachable only from this computer. Turning network access on lets other devices on the same network ask for permission, and nothing works until you approve them one by one.",
        )}
      />

      <SettingsSection
        title={t("Reachability")}
        description={t(
          "Approved devices borrow this computer's session, so they see the drive exactly as it is here. They do not sign in to Telegram themselves.",
        )}
      >
        <SettingsRow
          label={t("Reachable on the local network")}
          description={t(
            "Takes effect at the next start, because a listening socket cannot be widened while it is in use.",
          )}
        >
          <div className="flex items-center justify-end gap-3">
            {status.isPending ? <Spinner size="sm" /> : null}
            {current?.restartRequired ? (
              <Chip color="warning" variant="tertiary">
                {t("Restart needed")}
              </Chip>
            ) : null}
            <Switch
              aria-label={t("Reachable on the local network")}
              isSelected={enabled}
              isDisabled={busy}
              onChange={(isSelected) => network.mutate(isSelected)}
            >
              <Switch.Content>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
                <Label className="sr-only">{t("Reachable on the local network")}</Label>
              </Switch.Content>
            </Switch>
          </div>
        </SettingsRow>
        {enabled ? (
          <SettingsRow label={t("Warning")} align="start">
            <Typography.Paragraph className="text-xs leading-relaxed text-warning">
              {t(
                "While this is on, any device on the same network can reach the port. They still cannot use the drive without approval, but they can see that it is there.",
              )}
            </Typography.Paragraph>
          </SettingsRow>
        ) : null}
      </SettingsSection>

      <SettingsSection
        title={t("Where to open it")}
        description={t(
          "Type this address on the other device. It works only while this computer is running.",
        )}
      >
        {enabled && networkUrl && pwaUrl ? (
          <div className="grid gap-6 border-b border-border px-5 py-6 md:grid-cols-2 md:divide-x md:divide-border">
            <div className="flex flex-col items-center text-center md:pr-6">
              <Chip variant="tertiary" className="mb-3">
                {t("Step 1 · first time only")}
              </Chip>
              <div className="rounded-2xl bg-white p-3 shadow-lg shadow-black/10 ring-1 ring-black/5">
                <QRCodeSVG
                  value={setupUrl}
                  size={164}
                  level="M"
                  bgColor="#ffffff"
                  fgColor="#0f172a"
                  title={t("Scan to install the local certificate")}
                />
              </div>
              <p className="mt-3 text-sm font-semibold">{t("Install the local certificate first")}</p>
              <Typography.Paragraph className="mt-1 max-w-xs text-xs leading-relaxed text-muted">
                {t(
                  "Only the first time on a phone. The setup page has Android and iPhone instructions and then opens the HTTPS app.",
                )}
              </Typography.Paragraph>
              <a
                href={setupUrl}
                target="_blank"
                rel="noreferrer"
                className="mt-3 text-xs font-medium text-accent underline underline-offset-4"
              >
                {t("Open the phone setup page")}
              </a>
            </div>
            <div className="flex flex-col items-center text-center md:pl-6">
              <Chip color="success" variant="tertiary" className="mb-3">
                {t("Step 2 · install the app")}
              </Chip>
              <div className="rounded-2xl bg-white p-3 shadow-lg shadow-black/10 ring-1 ring-black/5">
                <QRCodeSVG
                  value={pwaUrl}
                  size={164}
                  level="M"
                  bgColor="#ffffff"
                  fgColor="#0f172a"
                  title={t("Scan to install the Teldrive app")}
                />
              </div>
              <p className="mt-3 text-sm font-semibold">{t("Scan to install Teldrive")}</p>
              <Typography.Paragraph className="mt-1 max-w-xs text-xs leading-relaxed text-muted">
                {t(
                  "Opens the trusted HTTPS address for the installable app. Approve the device once on the computer, then install it from the browser menu or the account page.",
                )}
              </Typography.Paragraph>
              <div className="mt-3 flex max-w-full flex-wrap items-center justify-center gap-2">
                <code className="min-w-0 break-all rounded-lg bg-default/20 px-2.5 py-1.5 text-xs">
                  {pwaUrl}
                </code>
                <Button size="sm" variant="tertiary" onPress={() => void copyValue(pwaUrl)}>
                  {t("Copy")}
                </Button>
              </div>
            </div>
          </div>
        ) : enabled && networkUrl ? (
          <div className="grid gap-5 border-b border-border px-5 py-6 md:grid-cols-[auto_minmax(0,1fr)] md:items-center">
            <div className="mx-auto rounded-2xl bg-white p-3 shadow-lg shadow-black/10 ring-1 ring-black/5">
              <QRCodeSVG
                value={networkUrl}
                size={180}
                level="M"
                bgColor="#ffffff"
                fgColor="#0f172a"
                title={t("Scan to open Teldrive on this network")}
              />
            </div>
            <div className="min-w-0 text-center md:text-left">
              <p className="text-base font-semibold">{t("Scan with your phone camera")}</p>
              <Typography.Paragraph className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-muted md:mx-0">
                {t(
                  "Open the camera on a phone or tablet on the same Wi-Fi, scan this code, and the drive opens directly in the browser.",
                )}
              </Typography.Paragraph>
              <div className="mt-4 flex flex-wrap items-center justify-center gap-2 md:justify-start">
                <code className="min-w-0 break-all rounded-lg bg-default/20 px-2.5 py-1.5 text-xs">
                  {networkUrl}
                </code>
                <Button size="sm" variant="tertiary" onPress={() => void copyValue(networkUrl)}>
                  {t("Copy")}
                </Button>
                {listening ? (
                  <Chip color="success" variant="tertiary">
                    {t("Listening")}
                  </Chip>
                ) : (
                  <Chip color="warning" variant="tertiary">
                    {t("Restart needed")}
                  </Chip>
                )}
              </div>
              {!listening ? (
                <Typography.Paragraph className="mt-3 text-xs leading-relaxed text-warning">
                  {t(
                    "Saved. Restart Teldrive once before scanning so the address above starts listening on this network.",
                  )}
                </Typography.Paragraph>
              ) : null}
              {listening && !pwaUrl ? (
                <Typography.Paragraph className="mt-3 text-xs leading-relaxed text-warning">
                  {t(
                    "HTTPS is not running yet. Restart Teldrive after enabling LAN access to install the PWA.",
                  )}
                </Typography.Paragraph>
              ) : null}
            </div>
          </div>
        ) : enabled ? (
          <SettingsRow label={t("No network address found")}>
            <div className="flex justify-end">
              <Typography.Paragraph className="max-w-md text-right text-xs text-muted">
                {t(
                  "This computer has no address another device could reach. Connect it to a network and reload this page.",
                )}
              </Typography.Paragraph>
            </div>
          </SettingsRow>
        ) : listening ? (
          <SettingsRow label={t("Still reachable until restart")}>
            <div className="flex justify-end">
              <Typography.Paragraph className="max-w-md text-right text-xs leading-relaxed text-warning">
                {t(
                  "Network access is switched off in settings. Restart Teldrive to stop listening on the local network; until then the previous address remains reachable.",
                )}
              </Typography.Paragraph>
            </div>
          </SettingsRow>
        ) : (
          <SettingsRow label={t("Network access is off")}>
            <div className="flex justify-end">
              <Typography.Paragraph className="max-w-md text-right text-xs text-muted">
                {t("Turn on network access above to show the address and QR code for other devices.")}
              </Typography.Paragraph>
            </div>
          </SettingsRow>
        )}
      </SettingsSection>

      <SettingsSection
        title={t("Waiting for you")}
        description={t("A request nobody answers is forgotten after ten minutes.")}
      >
        {pending.length === 0 ? (
          <SettingsRow label={t("Nothing is waiting")}>
            <div className="flex justify-end">
              <Typography.Paragraph className="text-xs text-muted">
                {t("Requests from other devices appear here.")}
              </Typography.Paragraph>
            </div>
          </SettingsRow>
        ) : (
          pending.map((device) => (
            <SettingsRow
              key={device.id}
              label={device.name}
              description={
                device.address
                  ? `${device.address} · ${formatMoment(device.createdAt)}`
                  : formatMoment(device.createdAt)
              }
            >
              <div className="flex items-center justify-end gap-3">
                <Button
                  variant="tertiary"
                  isDisabled={busy}
                  onPress={() => decide.mutate({ id: device.id, action: "deny" })}
                >
                  {t("Refuse")}
                </Button>
                <Button
                  variant="secondary"
                  isDisabled={busy}
                  onPress={() => decide.mutate({ id: device.id, action: "approve" })}
                >
                  {t("Approve")}
                </Button>
              </div>
            </SettingsRow>
          ))
        )}
      </SettingsSection>

      <SettingsSection
        title={t("Decided")}
        description={t(
          "Revoking ends access immediately. Forgetting removes the record, which is how a device is allowed to ask again.",
        )}
      >
        {decided.length === 0 ? (
          <SettingsRow label={t("No devices yet")}>
            <div className="flex justify-end">
              <Typography.Paragraph className="text-xs text-muted">
                {t("Approved and refused devices are listed here.")}
              </Typography.Paragraph>
            </div>
          </SettingsRow>
        ) : (
          decided.map((device) => (
            <SettingsRow key={device.id} label={device.name} description={describeDevice(device)}>
              <div className="flex items-center justify-end gap-3">
                {device.state === "approved" ? (
                  <Chip color="success" variant="tertiary">
                    {t("Approved")}
                  </Chip>
                ) : (
                  <Chip color="warning" variant="tertiary">
                    {t("Refused")}
                  </Chip>
                )}
                {device.state === "approved" ? (
                  <Button
                    variant="tertiary"
                    isDisabled={busy}
                    onPress={() => decide.mutate({ id: device.id, action: "deny" })}
                  >
                    {t("Revoke")}
                  </Button>
                ) : null}
                <Button
                  variant="tertiary"
                  isDisabled={busy}
                  onPress={() => decide.mutate({ id: device.id, action: "forget" })}
                >
                  {t("Forget")}
                </Button>
              </div>
            </SettingsRow>
          ))
        )}
      </SettingsSection>
    </>
  );
}

function describeDevice(device: LanDevice): string {
  const parts: string[] = [];
  if (device.address) parts.push(device.address);
  if (device.decidedAt) parts.push(formatMoment(device.decidedAt));
  if (device.lastSeenAt)
    parts.push(t("Last used {{time}}", { time: formatMoment(device.lastSeenAt) }));
  return parts.join(" · ");
}

function formatMoment(value: string): string {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString();
}
