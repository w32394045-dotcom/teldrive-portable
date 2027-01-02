import { Button, Label, ListBox, NumberField, Select, Spinner } from "@heroui/react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "sonner";
import { userMessage } from "@/api/errors";
import { queryKeys } from "@/api/query-keys";
import { SettingsPageHeader, SettingsRow, SettingsSection } from "@/components/settings-layout";
import {
  playbackSettingsQueryOptions,
  type PlaybackSettings,
  updatePlaybackSettings,
} from "@/features/playback/api";
import {
  alignedBufferBytes,
  BUFFER_PRESETS,
  BUFFER_UNIT_FACTORS,
  BUFFER_UNITS,
  bufferLabel,
  bufferUnitLimits,
  type BufferUnit,
  isPresetBuffer,
  splitBuffer,
} from "@/features/playback/buffer";
import { t } from "@/i18n";
import { getQueryClient } from "@/lib/queryClient";

export const Route = createFileRoute("/_settings/settings/playback")({
  component: PlaybackSettingsPage,
  pendingComponent: () => (
    <div className="flex justify-center py-16">
      <Spinner size="lg" />
    </div>
  ),
});

function PlaybackSettingsPage() {
  const query = useQuery(playbackSettingsQueryOptions());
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
        {t("Playback settings could not be loaded.")}
      </div>
    );
  }
  return <PlaybackSettingsForm settings={query.data} />;
}

function PlaybackSettingsForm({ settings }: { settings: PlaybackSettings }) {
  const parts = splitBuffer(settings.bufferBytes);
  const [customMode, setCustomMode] = useState(!isPresetBuffer(settings.bufferBytes));
  const [customValue, setCustomValue] = useState(parts.value);
  const [customUnit, setCustomUnit] = useState<BufferUnit>(parts.unit);
  const limits = bufferUnitLimits(customUnit);
  const customBytes = alignedBufferBytes(customValue, customUnit);
  const customValid =
    Number.isFinite(customValue) &&
    customValue > 0 &&
    customBytes >= settings.minBufferBytes &&
    customBytes <= settings.maxBufferBytes;

  const save = useMutation({
    mutationFn: updatePlaybackSettings,
    onSuccess: (saved) => {
      getQueryClient().setQueryData(queryKeys.playbackSettings, saved);
    },
    onError: (error) => {
      toast.error(t("Playback settings could not be saved"), {
        description: userMessage(error),
      });
    },
  });

  const selectedKey = customMode ? "custom" : String(settings.bufferBytes);

  const chooseBuffer = (key: string) => {
    if (key === "custom") {
      const next = splitBuffer(settings.bufferBytes);
      setCustomValue(next.value);
      setCustomUnit(next.unit);
      setCustomMode(true);
      return;
    }
    const bytes = Number(key);
    if (!Number.isFinite(bytes)) return;
    setCustomMode(false);
    save.mutate(bytes, {
      onError: () => setCustomMode(!isPresetBuffer(settings.bufferBytes)),
    });
  };

  const chooseUnit = (unit: BufferUnit) => {
    const bytes = customValue * BUFFER_UNIT_FACTORS[customUnit];
    const nextLimits = bufferUnitLimits(unit);
    const converted = Math.round(bytes / BUFFER_UNIT_FACTORS[unit]);
    setCustomUnit(unit);
    setCustomValue(Math.min(nextLimits.max, Math.max(nextLimits.min, converted)));
  };

  const applyCustom = () => {
    if (!customValid) return;
    save.mutate(customBytes, {
      onSuccess: (saved) => {
        const next = splitBuffer(saved.bufferBytes);
        setCustomValue(next.value);
        setCustomUnit(next.unit);
        setCustomMode(!isPresetBuffer(saved.bufferBytes));
      },
    });
  };

  return (
    <div className="space-y-6">
      <SettingsPageHeader
        title={t("Playback")}
        description={t("Streaming buffer and read-ahead settings for video and audio playback.")}
      />
      <SettingsSection
        title={t("Streaming buffer")}
        description={t("Teldrive reads ahead in memory while media is playing. A larger buffer helps high-bitrate videos ride out short network fluctuations.")}
      >
        <SettingsRow
          label={t("Buffer size")}
          description={t("Memory budget per active playback stream. Defaults to 128 MiB. Multiple streams can each use this amount; changes apply to new playback requests.")}
          align="start"
        >
          <div className="space-y-2">
            <Select
              aria-label={t("Buffer size")}
              selectedKey={selectedKey}
              isDisabled={save.isPending}
              onSelectionChange={(key) => chooseBuffer(String(key))}
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {BUFFER_PRESETS.map((bytes) => (
                    <ListBox.Item
                      key={bytes}
                      id={String(bytes)}
                      textValue={bufferLabel(bytes)}
                    >
                      {bufferLabel(bytes)}
                    </ListBox.Item>
                  ))}
                  <ListBox.Item id="custom" textValue={t("Custom…")}>
                    {t("Custom…")}
                  </ListBox.Item>
                </ListBox>
              </Select.Popover>
            </Select>
            {customMode ? (
              <div className="space-y-2">
                <div className="flex min-w-0 items-center gap-2">
                  <NumberField
                    aria-label={t("Custom buffer size")}
                    value={customValue}
                    minValue={limits.min}
                    maxValue={limits.max}
                    onChange={(next) => setCustomValue(next ?? limits.min)}
                    className="min-w-0 flex-1"
                  >
                    <Label className="sr-only">{t("Custom buffer size")}</Label>
                    <NumberField.Group>
                      <NumberField.DecrementButton />
                      <NumberField.Input />
                      <NumberField.IncrementButton />
                    </NumberField.Group>
                  </NumberField>
                  <Select
                    aria-label={t("Buffer unit")}
                    selectedKey={customUnit}
                    onSelectionChange={(key) => chooseUnit(String(key) as BufferUnit)}
                    className="w-24 shrink-0"
                  >
                    <Select.Trigger>
                      <Select.Value />
                      <Select.Indicator />
                    </Select.Trigger>
                    <Select.Popover>
                      <ListBox>
                        {BUFFER_UNITS.map((unit) => (
                          <ListBox.Item key={unit} id={unit} textValue={unit}>
                            {unit}
                          </ListBox.Item>
                        ))}
                      </ListBox>
                    </Select.Popover>
                  </Select>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-muted">
                    {customValid
                      ? t("Rounded up to 1 MiB blocks.")
                      : t("Enter a buffer size between 1 MiB and 4 GiB.")}
                  </span>
                  <Button
                    size="sm"
                    variant="secondary"
                    isDisabled={!customValid || save.isPending}
                    onPress={applyCustom}
                  >
                    {t("Apply")}
                  </Button>
                </div>
              </div>
            ) : null}
            <p className="text-xs leading-relaxed text-muted">
              {t("Reopen the video or restart the external player to use a new buffer size.")}
            </p>
          </div>
        </SettingsRow>
      </SettingsSection>
    </div>
  );
}
