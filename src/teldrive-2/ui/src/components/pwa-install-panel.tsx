import { Button, Chip, Typography } from "@heroui/react";
import { useSyncExternalStore } from "react";
import { toast } from "sonner";
import {
  installSnapshot,
  isStandaloneApp,
  promptInstall,
  subscribeInstall,
} from "@/features/pwa/install";
import { t } from "@/i18n";

/**
 * Install entry for the account page. The one-tap path appears when the
 * browser fires beforeinstallprompt; otherwise the copy points at the browser
 * menu's Add to Home Screen action rather than pretending install is broken.
 */
export function PwaInstallPanel() {
  const state = useSyncExternalStore(subscribeInstall, installSnapshot, () => ({
    canPrompt: false,
    standalone: false,
    secure: false,
  }));

  if (state.standalone) {
    return (
      <div className="flex items-center gap-2 text-sm text-muted">
        <Chip color="success" variant="tertiary">
          {t("Installed")}
        </Chip>
        <span>{t("Teldrive is running as an app on this device.")}</span>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <Typography.Paragraph className="text-sm leading-relaxed text-muted">
        {state.canPrompt
          ? t("Install Teldrive as an app: it opens in its own window without browser controls.")
          : state.secure
            ? t(
                "Use your browser menu and choose Install app or Add to Home Screen to keep Teldrive on your home screen.",
              )
            : t(
                "Open your browser menu and choose Add to Home Screen. On this LAN address the browser can add a shortcut; full offline app mode needs HTTPS or localhost.",
              )}
      </Typography.Paragraph>
      <div className="flex flex-wrap items-center gap-2">
        {state.canPrompt ? (
          <Button
            variant="primary"
            size="sm"
            onPress={async () => {
              const accepted = await promptInstall();
              if (accepted) toast.success(t("Teldrive was installed"));
            }}
          >
            {t("Install app")}
          </Button>
        ) : null}
        {!isStandaloneApp() ? (
          <Chip variant="tertiary">{t("PWA")}</Chip>
        ) : null}
      </div>
    </div>
  );
}
