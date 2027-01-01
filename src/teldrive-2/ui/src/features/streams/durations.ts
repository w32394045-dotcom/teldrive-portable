import { t } from "@/i18n";

export const MIN_DURATION_SECONDS = 60;
export const MAX_DURATION_SECONDS = 365 * 24 * 60 * 60;
export const UNLIMITED_SECONDS = -1;
export const DEFAULT_DURATION_SECONDS = 6 * 60 * 60;
export const DURATION_PRESETS = [600, 1800, 3600, 21600, 43200] as const;

export type DurationUnit = "minutes" | "hours" | "days";

export const DURATION_UNIT_SECONDS: Record<DurationUnit, number> = {
  minutes: 60,
  hours: 3600,
  days: 86400,
};

export function presetLabel(seconds: number): string {
  switch (seconds) {
    case 600:
      return t("10 minutes");
    case 1800:
      return t("30 minutes");
    case 3600:
      return t("1 hour");
    case 21600:
      return t("6 hours");
    case 43200:
      return t("12 hours");
    case UNLIMITED_SECONDS:
      return t("Unlimited");
    default:
      return t("Custom…");
  }
}

export function isPresetDuration(seconds: number) {
  return (DURATION_PRESETS as readonly number[]).includes(seconds);
}

export function splitDuration(seconds: number): { value: number; unit: DurationUnit } {
  if (seconds > 0 && seconds % 86400 === 0) return { value: seconds / 86400, unit: "days" };
  if (seconds > 0 && seconds % 3600 === 0) return { value: seconds / 3600, unit: "hours" };
  return { value: Math.max(1, Math.round(seconds / 60)), unit: "minutes" };
}

export function customDurationSeconds(value: number, unit: DurationUnit | string) {
  const factor = DURATION_UNIT_SECONDS[unit as DurationUnit] ?? 60;
  return Math.round(value * factor);
}

export function validFiniteDuration(seconds: number) {
  return Number.isFinite(seconds) && seconds >= MIN_DURATION_SECONDS && seconds <= MAX_DURATION_SECONDS;
}

export function formatRemaining(seconds: number) {
  if (seconds <= 0) return t("Expired");
  if (seconds < 60) return t("Less than a minute");
  const minutes = Math.ceil(seconds / 60);
  if (minutes < 60) return t("{{minutes}} min", { minutes });
  const hours = Math.floor(minutes / 60);
  const restMinutes = minutes % 60;
  if (hours < 24) {
    return restMinutes > 0
      ? t("{{hours}} h {{minutes}} min", { hours, minutes: restMinutes })
      : t("{{hours}} h", { hours });
  }
  const days = Math.floor(hours / 24);
  const restHours = hours % 24;
  return restHours > 0
    ? t("{{days}} d {{hours}} h", { days, hours: restHours })
    : t("{{days}} d", { days });
}
