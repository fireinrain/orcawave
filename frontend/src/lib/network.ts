import { ref } from "vue";

// 规格书 §17.3「离线且无缓存」：列表页需要知道当前是否离线，
// 这里统一监听浏览器 online/offline 事件，避免每个页面重复绑定。
export const offline = ref(typeof navigator !== "undefined" && navigator.onLine === false);

if (typeof window !== "undefined") {
  window.addEventListener("online", () => {
    offline.value = false;
  });
  window.addEventListener("offline", () => {
    offline.value = true;
  });
}

// 需要联网的列表页在离线且没有本地缓存时使用这套文案。
export const offlineEmpty = {
  title: "当前离线，且没有缓存内容",
  description: "网络恢复后重新加载即可；已下载的作品可在「下载」页离线播放。",
  actionLabel: "查看已下载内容",
};