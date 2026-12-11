import { createRouter, createWebHashHistory, type RouteRecordRaw } from "vue-router";

// 规格书 §4.3：页面切换滚动到顶部；前进/后退时恢复来源页的滚动位置。
// 使用 sessionStorage 保存每个路由 key 的偏移，避免刷新丢失。
const SCROLL_PREFIX = "orcawave.scroll.";

function readScroll(key: string): number {
  try {
    const raw = sessionStorage.getItem(SCROLL_PREFIX + key);
    return raw ? Number(raw) || 0 : 0;
  } catch {
    return 0;
  }
}

function writeScroll(key: string, top: number) {
  try {
    sessionStorage.setItem(SCROLL_PREFIX + key, String(top));
  } catch {
    // 存储不可用时仅跳过滚动记忆
  }
}

const routes: RouteRecordRaw[] = [
  { path: "/", redirect: "/discover" },
  { path: "/discover", name: "discover", component: () => import("./views/DiscoverView.vue") },
  { path: "/search", name: "search", component: () => import("./views/SearchView.vue") },
  { path: "/work/:rj", name: "work", component: () => import("./views/WorkView.vue"), props: true },
  {
    path: "/category/:kind",
    name: "category",
    component: () => import("./views/CategoryView.vue"),
  },
  {
    path: "/category/:kind/:id",
    name: "category-works",
    component: () => import("./views/CategoryView.vue"),
  },
  { path: "/favorites", name: "favorites", component: () => import("./views/FavoritesView.vue") },
  { path: "/history", name: "history", component: () => import("./views/HistoryView.vue") },
  { path: "/downloads", name: "downloads", component: () => import("./views/DownloadsView.vue") },
  { path: "/player", name: "player", component: () => import("./views/ImmersiveView.vue") },
  { path: "/settings", name: "settings", component: () => import("./views/SettingsView.vue") },
  { path: "/library", name: "library", component: () => import("./views/LibraryView.vue") },
  { path: "/library/playlists", name: "playlists", component: () => import("./views/PlaylistsView.vue") },
  {
    path: "/library/playlists/:id",
    name: "playlist-works",
    component: () => import("./views/PlaylistWorksView.vue"),
  },
  // 兼容旧路径
  { path: "/library/works", redirect: "/favorites" },
  { path: "/library/history", redirect: "/history" },
  { path: "/immersive", redirect: "/player" },
  { path: "/:pathMatch(.*)*", redirect: "/discover" },
];

export const router = createRouter({
  history: createWebHashHistory(),
  routes,
});

router.beforeEach((to, from) => {
  if (!from.name) return true;
  const main = document.querySelector<HTMLElement>("main");
  if (main) writeScroll(String(from.fullPath), main.scrollTop);
  return true;
});

router.afterEach((to, _from, failure) => {
  if (failure) return;
  const main = document.querySelector<HTMLElement>("main");
  if (!main) return;
  const saved = readScroll(String(to.fullPath));
  main.scrollTop = saved;
  if (saved <= 0) main.scrollTop = 0;
});
