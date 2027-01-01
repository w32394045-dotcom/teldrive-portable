import { Button, Chip, Spinner } from "@heroui/react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { $api } from "@/api/client";
import { userMessage } from "@/api/errors";
import { clearApiKey } from "@/auth/api-key";
import { useCurrentUser } from "@/auth/use-current-user";
import { SettingsPageHeader, SettingsRow, SettingsSection } from "@/components/settings-layout";
import { PwaInstallPanel } from "@/components/pwa-install-panel";
import { isLocalOrigin } from "@/auth/api-key";
import { leaveDevice } from "@/features/lan/request";
import { getQueryClient } from "@/lib/queryClient";
import LogoutIcon from "~icons/gravity-ui/arrow-right-from-square";
import { t } from "@/i18n";

export const Route = createFileRoute("/_settings/settings/")({
  component: AccountSettings,
  pendingComponent: () => (
    <div className="flex justify-center py-16">
      <Spinner size="lg" />
    </div>
  ),
});

function formatBytes(bytes: number) {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  const power = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / 1024 ** power).toFixed(power === 0 ? 0 : 1)} ${units[power]}`;
}

function AccountSettings() {
  const navigate = useNavigate();
  const user = useCurrentUser();
  const stats = $api.useSuspenseQuery(
    "get",
    "/v1/files/statistics/drive",
    {},
    { staleTime: 30_000 },
  );
  const logout = $api.useMutation("post", "/v1/auth/cookie/logout");

  const logOut = async () => {
    // Drop the stored API key first: it is the credential a key-based session
    // actually holds, and the cookie logout has nothing to revoke in that case.
    clearApiKey();
    if (!isLocalOrigin()) {
      await leaveDevice();
      getQueryClient().clear();
      await navigate({ to: "/login", search: { redirect: "/files" }, replace: true });
      return;
    }
    try {
      await logout.mutateAsync({});
    } catch (error) {
      toast.error(t("Unable to log out"), { description: userMessage(error) });
    }
    getQueryClient().clear();
    await navigate({ to: "/login", search: { redirect: "/files" }, replace: true });
  };

  const displayName = user.data.displayName || user.data.username || `User ${user.data.userId}`;

  return (
    <div className="space-y-6">
      <nav aria-label={t("More places")} className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:hidden">
        <Link
          to="/storage"
          className="rounded-2xl border border-border bg-surface px-3 py-3 text-center text-sm font-medium"
        >
          {t("Storage")}
        </Link>
        <Link
          to="/trash"
          className="rounded-2xl border border-border bg-surface px-3 py-3 text-center text-sm font-medium"
        >
          {t("Trash")}
        </Link>
        <Link
          to="/shared-with-me"
          search={{ path: "/", query: "", view: "list" }}
          className="rounded-2xl border border-border bg-surface px-3 py-3 text-center text-sm font-medium"
        >
          {t("Shared with me")}
        </Link>
        {user.data.capabilities.includes("system.manageUsers") ? (
          <Link
            to="/external-playback"
            className="rounded-2xl border border-border bg-surface px-3 py-3 text-center text-sm font-medium"
          >
            {t("External playback")}
          </Link>
        ) : null}
      </nav>
      <SettingsPageHeader
        title={t("Account")}
        description={t("Your authenticated Teldrive profile, storage usage, and current session.")}
        actions={
          <Button variant="danger" onPress={logOut} isDisabled={logout.isPending}>
            <LogoutIcon className="size-4" />
            {t("Log out")}
          </Button>
        }
      />
      <SettingsSection
        title={t("Profile")}
        description={t("This identity comes from your authenticated Telegram account.")}
      >
        <SettingsRow
          label={displayName}
          description={
            user.data.username ? `@${user.data.username}` : `Telegram user ${user.data.userId}`
          }
        >
          <div className="flex justify-end">
            <Chip
              variant="tertiary"
              color={
                user.data.role === "owner"
                  ? "accent"
                  : user.data.role === "admin"
                    ? "warning"
                    : "default"
              }
            >
              {user.data.role === "owner" ? t("Owner") : user.data.role === "admin" ? t("Admin") : t("User")}
            </Chip>
          </div>
        </SettingsRow>
        <SettingsRow
          label={t("Account created")}
          description={t("When this Teldrive profile was first created.")}
        >
          <p className="text-right text-sm text-muted">
            {new Date(user.data.createdAt).toLocaleString()}
          </p>
        </SettingsRow>
      </SettingsSection>
      <SettingsSection
        title={t("Drive statistics")}
        description={t("Current storage totals for this account.")}
      >
        <SettingsRow label={t("Files")}>
          <p className="text-right font-mono text-sm">{stats.data.totalFiles.toLocaleString()}</p>
        </SettingsRow>
        <SettingsRow label={t("Stored data")}>
          <p className="text-right font-mono text-sm">{formatBytes(stats.data.totalBytes)}</p>
        </SettingsRow>
        <SettingsRow label={t("Open uploads")}>
          <p className="text-right font-mono text-sm">{stats.data.openUploads.toLocaleString()}</p>
        </SettingsRow>
      </SettingsSection>
      <SettingsSection
        title={t("Install Teldrive as an app")}
        description={t("Use Teldrive from your home screen with its own app window.")}
      >
        <div className="px-5 py-4">
          <PwaInstallPanel />
        </div>
      </SettingsSection>
    </div>
  );
}
