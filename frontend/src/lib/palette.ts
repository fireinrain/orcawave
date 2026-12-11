interface CoverTheme {
  primary: string;
  secondary: string;
}

const DEFAULT_THEME: CoverTheme = { primary: "#9277e8", secondary: "#a58df0" };

const SAMPLE_SIZE = 48;
const HUE_BUCKETS = 12;
const CACHE_LIMIT = 24;

const cache = new Map<string, CoverTheme | null>();

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function rgbToHsl(r: number, g: number, b: number): { h: number; s: number; l: number } {
  const rn = r / 255;
  const gn = g / 255;
  const bn = b / 255;
  const max = Math.max(rn, gn, bn);
  const min = Math.min(rn, gn, bn);
  const l = (max + min) / 2;
  const delta = max - min;
  if (delta === 0) return { h: 0, s: 0, l };
  const s = delta / (1 - Math.abs(2 * l - 1));
  let h: number;
  if (max === rn) {
    h = ((gn - bn) / delta) % 6;
  } else if (max === gn) {
    h = (bn - rn) / delta + 2;
  } else {
    h = (rn - gn) / delta + 4;
  }
  h *= 60;
  if (h < 0) h += 360;
  return { h, s, l };
}

function hslToHex(h: number, s: number, l: number): string {
  const hue = ((h % 360) + 360) % 360;
  const sat = clamp(s, 0, 1);
  const light = clamp(l, 0, 1);
  const c = (1 - Math.abs(2 * light - 1)) * sat;
  const x = c * (1 - Math.abs(((hue / 60) % 2) - 1));
  const m = light - c / 2;
  let r = 0;
  let g = 0;
  let b = 0;
  if (hue < 60) {
    r = c;
    g = x;
  } else if (hue < 120) {
    r = x;
    g = c;
  } else if (hue < 180) {
    g = c;
    b = x;
  } else if (hue < 240) {
    g = x;
    b = c;
  } else if (hue < 300) {
    r = x;
    b = c;
  } else {
    r = c;
    b = x;
  }
  const toHex = (v: number) =>
    Math.round((v + m) * 255)
      .toString(16)
      .padStart(2, "0");
  return `#${toHex(r)}${toHex(g)}${toHex(b)}`;
}

function pickTheme(data: Uint8ClampedArray): CoverTheme | null {
  const weight = new Float64Array(HUE_BUCKETS);
  const sumR = new Float64Array(HUE_BUCKETS);
  const sumG = new Float64Array(HUE_BUCKETS);
  const sumB = new Float64Array(HUE_BUCKETS);

  for (let i = 0; i < data.length; i += 4) {
    if (data[i + 3] < 128) continue;
    const { h, s, l } = rgbToHsl(data[i], data[i + 1], data[i + 2]);
    if (s < 0.18 || l < 0.1 || l > 0.94) continue;
    const bucket = Math.min(HUE_BUCKETS - 1, Math.floor((h / 360) * HUE_BUCKETS));
    const w = 0.35 + s * 0.65;
    weight[bucket] += w;
    sumR[bucket] += data[i] * w;
    sumG[bucket] += data[i + 1] * w;
    sumB[bucket] += data[i + 2] * w;
  }

  let best = -1;
  for (let i = 0; i < HUE_BUCKETS; i += 1) {
    if (weight[i] > 0 && (best === -1 || weight[i] > weight[best])) best = i;
  }
  if (best === -1 || weight[best] === 0) return null;

  const r = sumR[best] / weight[best];
  const g = sumG[best] / weight[best];
  const b = sumB[best] / weight[best];
  const base = rgbToHsl(r, g, b);

  const primary = hslToHex(base.h, clamp(base.s * 1.12, 0.52, 0.9), clamp(base.l, 0.46, 0.6));
  const secondary = hslToHex(base.h + 26, clamp(base.s * 1.2, 0.6, 0.95), clamp(base.l - 0.1, 0.38, 0.52));
  return { primary, secondary };
}

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("cover load failed"));
    img.src = url;
  });
}

async function analyze(url: string): Promise<CoverTheme | null> {
  const res = await fetch(url, { cache: "force-cache" });
  if (!res.ok) return null;
  const blob = await res.blob();
  const objectUrl = URL.createObjectURL(blob);
  try {
    const img = await loadImage(objectUrl);
    const canvas = document.createElement("canvas");
    canvas.width = SAMPLE_SIZE;
    canvas.height = SAMPLE_SIZE;
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    if (!ctx) return null;
    ctx.drawImage(img, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE);
    return pickTheme(ctx.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE).data);
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}

export async function extractCoverTheme(url: string): Promise<CoverTheme | null> {
  if (!url) return null;
  if (cache.has(url)) return cache.get(url) ?? null;
  try {
    const theme = await analyze(url);
    if (cache.size >= CACHE_LIMIT) {
      const oldest = cache.keys().next().value;
      if (typeof oldest === "string") cache.delete(oldest);
    }
    cache.set(url, theme);
    return theme;
  } catch {
    cache.set(url, null);
    return null;
  }
}

export function applyCoverTheme(theme: CoverTheme | null): void {
  const root = document.documentElement;
  const applied = theme ?? DEFAULT_THEME;
  root.style.setProperty("--theme-1", applied.primary);
  root.style.setProperty("--theme-2", applied.secondary);
  root.style.setProperty(
    "--grad",
    `linear-gradient(135deg, ${applied.primary} 0%, ${applied.secondary} 100%)`,
  );
}

export function resetCoverTheme(): void {
  const root = document.documentElement;
  root.style.removeProperty("--theme-1");
  root.style.removeProperty("--theme-2");
  root.style.removeProperty("--grad");
}