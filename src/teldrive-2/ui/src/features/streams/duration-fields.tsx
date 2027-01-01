import { Label, ListBox, NumberField, Select } from "@heroui/react";
import { t } from "@/i18n";
import { type DurationUnit } from "./durations";

const UNITS: Array<{ id: DurationUnit; label: string }> = [
  { id: "minutes", label: "minutes" },
  { id: "hours", label: "hours" },
  { id: "days", label: "days" },
];

export function DurationFields({
  value,
  unit,
  onValueChange,
  onUnitChange,
}: {
  value: number;
  unit: DurationUnit;
  onValueChange: (value: number) => void;
  onUnitChange: (unit: DurationUnit) => void;
}) {
  return (
    <div className="flex min-w-0 items-center gap-2">
      <NumberField
        aria-label={t("Duration value")}
        value={value}
        minValue={1}
        maxValue={unit === "minutes" ? 525600 : unit === "hours" ? 8760 : 365}
        onChange={(next) => onValueChange(next ?? 1)}
        className="min-w-0 flex-1"
      >
        <Label className="sr-only">{t("Duration value")}</Label>
        <NumberField.Group>
          <NumberField.DecrementButton />
          <NumberField.Input />
          <NumberField.IncrementButton />
        </NumberField.Group>
      </NumberField>
      <Select
        aria-label={t("Duration unit")}
        selectedKey={unit}
        onSelectionChange={(key) => onUnitChange(String(key) as DurationUnit)}
        className="w-28 shrink-0"
      >
        <Select.Trigger>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {UNITS.map((entry) => (
              <ListBox.Item key={entry.id} id={entry.id} textValue={t(entry.label)}>
                {t(entry.label)}
              </ListBox.Item>
            ))}
          </ListBox>
        </Select.Popover>
      </Select>
    </div>
  );
}
