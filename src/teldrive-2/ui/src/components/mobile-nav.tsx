import { useQuery } from "@tanstack/react-query";
import { Link, useLocation } from "@tanstack/react-router";
import { currentUserQueryOptions } from "@/auth/queries";
import { cn } from "@heroui/react";
import FolderIcon from "~icons/gravity-ui/folder";
import SearchIcon from "~icons/gravity-ui/magnifier";
import TasksIcon from "~icons/gravity-ui/list-ul";
import SettingsIcon from "~icons/gravity-ui/gear";
import ShareIcon from "~icons/gravity-ui/link";
import { t } from "@/i18n";

/**
 * The remote/mobile shell's primary navigation. It is intentionally separate
 * from the desktop sidebar: a phone gets thumb-reachable tabs and never has to
 * open a hamburger drawer to switch between files, search, sharing, tasks and
 * account settings.
 */
export function MobileNav() {
  const pathname = useLocation({ select: (location) => location.pathname });
  const { data: user } = useQuery(currentUserQueryOptions());
  const canManageTasks = Boolean(user?.capabilities.includes("system.manageJobs"));

  const items = [
    {
      label: "Files",
      path: "/files",
      icon: FolderIcon,
      active: pathname === "/files" || pathname === "/trash" || pathname === "/storage",
    },
    { label: "Search", path: "/search", icon: SearchIcon, active: pathname === "/search" },
    {
      label: "Shared",
      path: "/shared",
      icon: ShareIcon,
      active: pathname === "/shared" || pathname === "/shared-with-me",
    },
    ...(canManageTasks
      ? [
          {
            label: "Tasks",
            path: "/tasks",
            icon: TasksIcon,
            active: pathname === "/tasks" || pathname.startsWith("/tasks/"),
          },
        ]
      : []),
    {
      label: "Account",
      path: "/settings",
      icon: SettingsIcon,
      active: pathname === "/settings" || pathname.startsWith("/settings/"),
    },
  ];

  return (
    <nav
      aria-label={t("Mobile navigation")}
      className="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-background/95 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden"
    >
      <div
        className="grid h-16 items-stretch px-1"
        style={{ gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}
      >
        {items.map((item) => (
          <Link
            key={item.path}
            to={item.path}
            aria-current={item.active ? "page" : undefined}
            className={cn(
              "relative flex min-w-0 flex-col items-center justify-center gap-1 rounded-xl px-1 text-[11px] font-medium transition-colors",
              item.active ? "text-accent" : "text-muted active:bg-default/30",
            )}
          >
            <span
              className={cn(
                "absolute top-1.5 h-1 w-6 rounded-full transition-opacity",
                item.active ? "bg-accent opacity-100" : "opacity-0",
              )}
            />
            <item.icon className="mt-1 size-5 shrink-0" />
            <span className="truncate">{t(item.label)}</span>
          </Link>
        ))}
      </div>
    </nav>
  );
}
