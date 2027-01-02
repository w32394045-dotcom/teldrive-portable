export type BufferUnit = "KiB" | "MiB" | "GiB";

export const BUFFER_UNIT_FACTORS: Record<BufferUnit, number> = {
  KiB: 1024,
  MiB: 1024 * 1024,
  GiB: 1024 * 1024 * 1024,
};

export const MIN_BUFFER_BYTES = 1024 * 1024;
export const MAX_BUFFER_BYTES = 4 * 1024 * 1024 * 1024;
export const DEFAULT_BUFFER_BYTES = 128 * 1024 * 1024;
export const BUFFER_CHUNK_BYTES = 1024 * 1024;

export const BUFFER_PRESETS = [32, 128, 256, 512, 1024].map((mib) => mib * 1024 * 1024);

export const BUFFER_UNITS: BufferUnit[] = ["KiB", "MiB", "GiB"];

export function isPresetBuffer(bytes: number) {
  return BUFFER_PRESETS.includes(bytes);
}

export function bufferLabel(bytes: number) {
  if (bytes % BUFFER_UNIT_FACTORS.GiB === 0) return `${bytes / BUFFER_UNIT_FACTORS.GiB} GiB`;
  if (bytes % BUFFER_UNIT_FACTORS.MiB === 0) return `${bytes / BUFFER_UNIT_FACTORS.MiB} MiB`;
  return `${Math.round(bytes / BUFFER_UNIT_FACTORS.KiB)} KiB`;
}

export function splitBuffer(bytes: number): { value: number; unit: BufferUnit } {
  if (bytes >= BUFFER_UNIT_FACTORS.GiB && bytes % BUFFER_UNIT_FACTORS.GiB === 0) {
    return { value: bytes / BUFFER_UNIT_FACTORS.GiB, unit: "GiB" };
  }
  if (bytes >= BUFFER_UNIT_FACTORS.MiB && bytes % BUFFER_UNIT_FACTORS.MiB === 0) {
    return { value: bytes / BUFFER_UNIT_FACTORS.MiB, unit: "MiB" };
  }
  return { value: Math.max(1, Math.round(bytes / BUFFER_UNIT_FACTORS.KiB)), unit: "KiB" };
}

export function bufferUnitLimits(unit: BufferUnit) {
  const factor = BUFFER_UNIT_FACTORS[unit];
  return {
    min: Math.max(1, Math.ceil(MIN_BUFFER_BYTES / factor)),
    max: Math.floor(MAX_BUFFER_BYTES / factor),
  };
}

/** Convert a custom value to bytes, rounding up to the 1 MiB Telegram read block. */
export function alignedBufferBytes(value: number, unit: BufferUnit) {
  const bytes = value * BUFFER_UNIT_FACTORS[unit];
  if (!Number.isFinite(bytes) || bytes <= 0) return 0;
  return Math.ceil(bytes / BUFFER_CHUNK_BYTES) * BUFFER_CHUNK_BYTES;
}
