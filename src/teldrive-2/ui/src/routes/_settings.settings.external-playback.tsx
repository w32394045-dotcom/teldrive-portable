import { Button, Label, ListBox, Select, Spinner } from "@heroui/react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "sonner";
import { userMessage } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { SettingsPageHeader, SettingsRow, SettingsSection } from "@/components/settings-layout";
import {
  externalPlaybackSettingsQueryOptions,
  type ExternalPlaybackSettings,
  type StreamProtocol,
  updateExternalPlaybackSettings,
} from "@/features/streams/api";
import { DurationFields } from "@/features/streams/duration-fields";
import {
  customDurationSeconds,
  DEFAULT_DURATION_SECONDS,
  DURATION_PRESETS,
  type DurationUnit,
  isPresetDuration,
  presetLabel,
  splitDuration,
  UNLIMITED_SECONDS,
  validFiniteDuration,
} from "@/features/streams/durations";
import { t } from "@/i18n";
import { getQueryClient } from "@/lib/queryClient";

export const Route = createFileRoute("/_settings/settings/external-playback")({
  component: ExternalPlaybackSettingsPage,
  pendingComponent: () => (
    <div className="flex justify-center py-16">
      <Spinner size="lg" />
    </div>
  ),
});

function ExternalPlaybackSettingsPage() {
  const query = useQuery(externalPlaybackSettingsQueryOptions());
  if (query.isPending) {
    return (
      <div className="flex justify-center py-16">
        <Spinner size="lg" />
      </div>
    );
  }
  if (query.isError || !query.data) {
    return (
      <div className="py-12 text-sm text-muted">
        {t("External playback settings could not be loaded.")}
      </div>
    );
  }
  return <ExternalPlaybackSettingsForm initial={query.data} />;
}

function initialCustom(seconds: number) {
  return splitDuration(seconds > 0 ? seconds : DEFAULT_DURATION_SECONDS);
}

function ExternalPlaybackSettingsForm({ initial }: { initial: ExternalPlaybackSettings }) {
  const settings = initial;
  const [customMode, setCustomMode] = useState(
    !isPresetDuration(settings.defaultDurationSeconds) &&
      settings.defaultDurationSeconds !== UNLIMITED_SECONDS,
  );
  const initialParts = initialCustom(settings.defaultDurationSeconds);
  const [customValue, setCustomValue] = useState(initialParts.value);
  const [customUnit, setCustomUnit] = useState<DurationUnit>(initialParts.unit);
  const customSeconds = customDurationSeconds(customValue, customUnit);

  const save = useMutation({
    mutationFn: (patch: { defaultDurationSeconds: number; protocol: StreamProtocol }) =>
      updateExternalPlaybackSettings(patch),
    onSuccess: (saved) => {
      getQueryClient().setQueryData(queryKeys.externalPlaybackSettings, saved);
    },
    onError: (error) => {
      toast.error(t("External playback settings could not be saved"), {
        description: userMessage(error),
      });
    },
  });

  const selectedDuration = customMode
    ? "custom"
    : settings.defaultDurationSeconds === UNLIMITED_SECONDS
      ? "unlimited"
      : String(settings.defaultDurationSeconds);

  const saveDuration = (seconds: number) => {
    setCustomMode(!isPresetDuration(seconds) && seconds !== UNLIMITED_SECONDS);
    save.mutate(
      { defaultDurationSeconds: seconds, protocol: settings.protocol },
      {
        onError: () => {
          setCustomMode(
            !isPresetDuration(settings.defaultDurationSeconds) &&
              settings.defaultDurationSeconds !== UNLIMITED_SECONDS,
          );
        },
      },
    );
  };

  const chooseDuration = (key: string) => {
    if (key === "custom") {
      const parts = initialCustom(settings.defaultDurationSeconds);
      setCustomValue(parts.value);
      setCustomUnit(parts.unit);
      setCustomMode(true);
      return;
    }
    const seconds = key === "unlimited" ? UNLIMITED_SECONDS : Number(key);
    if (!Number.isFinite(seconds)) return;
    saveDuration(seconds);
  };

  const chooseProtocol = (protocol: StreamProtocol) => {
    save.mutate({ defaultDurationSeconds: settings.defaultDurationSeconds, protocol });
  };

  return (
    <div className="space-y-6">
      <SettingsPageHeader
        title={t("External playback")}
        description={t("How external-player links are created.")}
      />
      <SettingsSection
        title={t("Link defaults")}
        description={t("Changes affect new links. Existing links keep their own duration and protocol.")}
      >
        <SettingsRow
          label={t("Default duration")}
          description={t("Automatically closes new external playback links after this time.")}
          align="start"
        >
          <div className="space-y-2">
            <Select
              aria-label={t("Default duration")}
              selectedKey={selectedDuration}
              isDisabled={save.isPending}
              onSelectionChange={(key) => chooseDuration(String(key))}
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {DURATION_PRESETS.map((seconds) => (
                    <ListBox.Item
                      key={seconds}
                      id={String(seconds)}
                      textValue={presetLabel(seconds)}
                    >
                      {presetLabel(seconds)}
                    </ListBox.Item>
                  ))}
                  <ListBox.Item
                    id="unlimited"
                    textValue={presetLabel(UNLIMITED_SECONDS)}
                  >
                    {presetLabel(UNLIMITED_SECONDS)}
                  </ListBox.Item>
                  <ListBox.Item id="custom" textValue={t("Custom…")}>
                    {t("Custom…")}
                  </ListBox.Item>
                </ListBox>
              </Select.Popover>
            </Select>
            {customMode ? (
              <div className="space-y-2">
                <DurationFields
                  value={customValue}
                  unit={customUnit}
                  onValueChange={setCustomValue}
                  onUnitChange={setCustomUnit}
                />
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-muted">
                    {validFiniteDuration(customSeconds)
                      ? t("Between 1 minute and 365 days.")
                      : t("Enter a duration between 1 minute and 365 days.")}
                  </span>
                  <Button
                    size="sm"
                    variant="secondary"
                    isDisabled={!validFiniteDuration(customSeconds) || save.isPending}
                    onPress={() => saveDuration(customSeconds)}
                  >
                    {t("Apply")}
                  </Button>
                </div>
              </div>
            ) : null}
            {settings.defaultDurationSeconds === UNLIMITED_SECONDS && !customMode ? (
              <p className="text-xs leading-relaxed text-muted">
                {t("Links without an expiry can still be ended at any time from External playback.")}
              </p>
            ) : null}
          </div>
        </SettingsRow>
        <SettingsRow
          label={t("Link protocol")}
          description={t("HTTP has the widest external-player compatibility. HTTPS requires the player to trust this computer's local CA.")}
        >
          <Select
            aria-label={t("Link protocol")}
            selectedKey={settings.protocol}
            isDisabled={save.isPending}
            onSelectionChange={(key) =>
              chooseProtocol(String(key) === "https" ? "https" : "http")
            }
          >
            <Select.Trigger>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                <ListBox.Item id="http" textValue={t("HTTP (recommended)")}>
                  {t("HTTP (recommended)")}
                </ListBox.Item>
                <ListBox.Item
                  id="https"
                  textValue={t("HTTPS")}
                  isDisabled={!settings.httpsAvailable}
                >
                  <Label>{t("HTTPS")}</Label>
                </ListBox.Item>
              </ListBox>
            </Select.Popover>
          </Select>
        </SettingsRow>
      </SettingsSection>
    </div>
  );
}
