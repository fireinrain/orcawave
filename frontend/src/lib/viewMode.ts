import { ref } from "vue";

export type ViewMode = "grid" | "compact" | "list";

const STORAGE_KEY = "orcawave.viewMode";

const VALID: ViewMode[] = ["grid", "compact", "list"];

function initial(): ViewMode {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return VALID.includes(raw as ViewMode) ? (raw as ViewMode) : "grid";
  } catch {
    return "grid";
  }
}

export const viewMode = ref<ViewMode>(initial());

export function setViewMode(mode: ViewMode) {
  viewMode.value = mode;
  try {
    localStorage.setItem(STORAGE_KEY, mode);
  } catch {
    // 存储不可用时仅保留内存状态
  }
}
