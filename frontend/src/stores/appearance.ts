import { defineStore } from "pinia";
import { ref } from "vue";

export type FontScale = 100 | 115 | 130;
export type Density = "cozy" | "compact";
// Theme 对齐站点侧边栏「夜间模式 nights_stay」：midnight 为默认深色，
// dim 为更柔和的低对比夜间主题。
// 规格书 §16「主题」支持跟随系统（P1），system 时按系统深浅色解析为实际主题。
export type Theme = "midnight" | "dim" | "system";

interface Appearance {
  fontScale: FontScale;
  density: Density;
  motion: boolean;
  theme: Theme;
}

const STORAGE_KEY = "orcawave.appearance";

const defaults: Appearance = { fontScale: 100, density: "cozy", motion: true, theme: "midnight" };

function readStored(): Appearance {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return { ...defaults };
    const parsed = JSON.parse(raw) as Partial<Appearance>;
    const fontScale = [100, 115, 130].includes(Number(parsed.fontScale))
      ? (Number(parsed.fontScale) as FontScale)
      : defaults.fontScale;
    return {
      fontScale,
      density: parsed.density === "compact" ? "compact" : "cozy",
      motion: parsed.motion !== false,
      theme: parsed.theme === "dim" || parsed.theme === "system" ? parsed.theme : "midnight",
    };
  } catch {
    return { ...defaults };
  }
}

export const useAppearanceStore = defineStore("appearance", () => {
  const fontScale = ref<FontScale>(defaults.fontScale);
  const density = ref<Density>(defaults.density);
  const motion = ref(defaults.motion);
  const theme = ref<Theme>(defaults.theme);

  const systemDark = ref(true);
  let systemWatcher: MediaQueryList | null = null;

  function resolvedTheme(): "midnight" | "dim" {
    if (theme.value === "dim") return "dim";
    if (theme.value === "system" && !systemDark.value) return "dim";
    return "midnight";
  }

  function apply() {
    const root = document.documentElement;
    root.style.setProperty("--app-scale", String(fontScale.value / 100));
    root.setAttribute("data-density", density.value);
    root.setAttribute("data-motion", motion.value ? "on" : "off");
    root.setAttribute("data-theme", resolvedTheme());
  }

  function watchSystemTheme() {
    if (systemWatcher || typeof window.matchMedia !== "function") return;
    systemWatcher = window.matchMedia("(prefers-color-scheme: dark)");
    systemDark.value = systemWatcher.matches;
    systemWatcher.addEventListener("change", (event) => {
      systemDark.value = event.matches;
      if (theme.value === "system") apply();
    });
  }

  function persist() {
    try {
      localStorage.setItem(
        STORAGE_KEY,
        JSON.stringify({
          fontScale: fontScale.value,
          density: density.value,
          motion: motion.value,
          theme: theme.value,
        }),
      );
    } catch {
      // 存储不可用时仅保留内存状态
    }
  }

  function hydrate() {
    const stored = readStored();
    fontScale.value = stored.fontScale;
    density.value = stored.density;
    motion.value = stored.motion;
    theme.value = stored.theme;
    watchSystemTheme();
    apply();
  }

  function update(patch: Partial<Appearance>) {
    if (patch.fontScale !== undefined) fontScale.value = patch.fontScale;
    if (patch.density !== undefined) density.value = patch.density;
    if (patch.motion !== undefined) motion.value = patch.motion;
    if (patch.theme !== undefined) theme.value = patch.theme;
    watchSystemTheme();
    apply();
    persist();
  }

  return { fontScale, density, motion, theme, hydrate, update, apply };
});
