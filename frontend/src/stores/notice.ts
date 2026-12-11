import { defineStore } from "pinia";
import { ref } from "vue";

export type NoticeKind = "info" | "warn" | "error";

export const useNoticeStore = defineStore("notice", () => {
  const message = ref("");
  const kind = ref<NoticeKind>("info");
  let timer: number | undefined;

  function clear() {
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timer = undefined;
    }
    message.value = "";
  }

  function push(text: string, nextKind: NoticeKind = "info", ttl = 5000) {
    if (!text) return;
    if (timer !== undefined) window.clearTimeout(timer);
    message.value = text;
    kind.value = nextKind;
    timer = window.setTimeout(() => {
      timer = undefined;
      message.value = "";
    }, ttl);
  }

  return { message, kind, push, clear };
});
