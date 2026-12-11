<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { useSettingsStore } from "../stores/settings";
import { usePlayerStore } from "../stores/player";
import { useAppearanceStore } from "../stores/appearance";
import { library, player as playerApi, settings } from "../lib/api";
import type { Settings } from "../lib/types";
import { userMessage } from "../lib/errors";

const settingsStore = useSettingsStore();
const playerStore = usePlayerStore();
const appearanceStore = useAppearanceStore();
const fontScaleOptions = [100, 115, 130] as const;
const saved = ref(false);
const saveError = ref("");
const checking = ref(false);
const healthMessage = ref("");

const baseUrl = ref("");
const language = ref("");
const preferLossless = ref(false);
const mediaMode = ref("");
const sleepFadeSec = ref(15);
const proxyUrl = ref("");
const playbackRate = ref(1);
const markTargetPlaylist = ref("");
const markTargetLoading = ref(false);

const volume = ref(70);
const repeatMode = ref("off");
const autoResume = ref("ask");
const keepRateOnTrackChange = ref(true);
const startPage = ref("discover");
const closeBehavior = ref("quit");
const requestTimeoutSec = ref(15);
const subtitleEnabled = ref(true);
const subtitleFontSize = ref(22);
const subtitleOffsetMs = ref(0);
const subtitleBgOpacity = ref(40);
const cacheLimitMB = ref(2048);
const coverProtection = ref(false);
const historyEnabled = ref(true);
const theme = ref("midnight");

const appVersion = ref("");
const appDataDir = ref("");
const cacheBytes = ref(0);
const cachePath = ref("");
const cacheBusy = ref(false);
const cacheMessage = ref("");
const privacyMessage = ref("");

const cacheUsageText = computed(() => {
  const bytes = cacheBytes.value;
  if (bytes <= 0) return "0 MB";
  const mb = bytes / (1024 * 1024);
  return mb >= 1024 ? `${(mb / 1024).toFixed(2)} GB` : `${mb.toFixed(1)} MB`;
});

const accountName = ref("");
const accountPassword = ref("");
const accountMessage = ref("");
const accountBusy = ref(false);
const accountSignedIn = ref(false);
const accountGroup = ref("");

// 规格书 §6.9：设置采用左侧二级分类 + 右侧表单内容
const sections = [
  { key: "general", label: "通用" },
  { key: "playback", label: "播放" },
  { key: "subtitle", label: "字幕" },
  { key: "network", label: "网络" },
  { key: "cache", label: "缓存" },
  { key: "privacy", label: "隐私" },
  { key: "shortcuts", label: "快捷键" },
  { key: "about", label: "关于" },
] as const;

const activeSection = ref<string>("general");

const route = useRoute();
watch(
  () => route.query.section,
  (section) => {
    if (typeof section === "string" && sections.some((s) => s.key === section)) {
      activeSection.value = section;
    }
  },
  { immediate: true },
);

const shortcuts = [
  { keys: "⌘K", label: "聚焦搜索框" },
  { keys: "空格", label: "播放 / 暂停" },
  { keys: "⌘→ / ⌘←", label: "下一轨 / 上一轨" },
  { keys: "⌘↑ / ⌘↓", label: "音量加减 5%" },
  { keys: "⌘D", label: "收藏当前作品" },
  { keys: "⌘L", label: "当前作品加入队列" },
  { keys: "S", label: "开启 30 分钟睡眠定时" },
  { keys: "Esc", label: "退出沉浸播放页" },
];

const proxyPresets = [
  { key: "socks5://127.0.0.1:7890", label: "socks5" },
  { key: "http://127.0.0.1:7890", label: "http" },
  { key: "https://127.0.0.1:7890", label: "https" },
];

const languageOptions = [
  { key: "zh-cn", label: "简体中文" },
  { key: "ja-jp", label: "日本語" },
  { key: "en-us", label: "English" },
];

const themeOptions = [
  { key: "midnight", label: "深色" },
  { key: "dim", label: "夜间" },
  { key: "system", label: "跟随系统" },
];

const startPageOptions = [
  { key: "discover", label: "发现页" },
  { key: "last", label: "恢复上次页面" },
];

const closeBehaviorOptions = [
  { key: "quit", label: "退出应用" },
  { key: "tray", label: "最小化到托盘" },
];

const repeatOptions = [
  { key: "off", label: "顺序播放" },
  { key: "queue", label: "列表循环" },
  { key: "one", label: "单曲循环" },
] as const;

const autoResumeOptions = [
  { key: "ask", label: "询问" },
  { key: "auto", label: "自动续播" },
  { key: "off", label: "关闭" },
];

const cacheLimitOptions = [512, 1024, 2048, 5120, 10240];
const timeoutOptions = [10, 15, 30, 60];

function applySettings(next: Settings) {
  baseUrl.value = next.baseUrl;
  language.value = next.language;
  preferLossless.value = next.preferLossless;
  mediaMode.value = next.mediaMode;
  sleepFadeSec.value = next.sleepFadeSec;
  proxyUrl.value = next.proxyUrl;
  playbackRate.value = next.playbackRate || 1;
  volume.value = Math.round(next.volume * 100);
  repeatMode.value = next.repeatMode;
  autoResume.value = next.autoResume;
  keepRateOnTrackChange.value = next.keepRateOnTrackChange;
  startPage.value = next.startPage;
  closeBehavior.value = next.closeBehavior;
  requestTimeoutSec.value = next.requestTimeoutSec;
  subtitleEnabled.value = next.subtitleEnabled;
  subtitleFontSize.value = next.subtitleFontSize;
  subtitleOffsetMs.value = next.subtitleOffsetMs;
  subtitleBgOpacity.value = Math.round(next.subtitleBgOpacity * 100);
  cacheLimitMB.value = next.cacheLimitMB;
  coverProtection.value = next.coverProtection;
  historyEnabled.value = next.historyEnabled;
  theme.value = next.theme;
}

// 规格书 §6.9：所有设置修改后即时生效，因此统一走 patch 保存。
async function apply(patch: Partial<Settings>) {
  saveError.value = "";
  try {
    await settingsStore.update(patch);
  } catch (err) {
    saveError.value = userMessage(err);
    return;
  }
  saved.value = true;
  window.setTimeout(() => (saved.value = false), 1400);
}

async function setLanguage(value: string) {
  language.value = value;
  await apply({ language: value });
}

async function setTheme(value: string) {
  theme.value = value;
  if (value === "dim" || value === "midnight" || value === "system") {
    appearanceStore.update({ theme: value });
  }
  await apply({ theme: value });
}

async function setStartPage(value: string) {
  startPage.value = value;
  await apply({ startPage: value });
}

async function setCloseBehavior(value: string) {
  closeBehavior.value = value;
  await apply({ closeBehavior: value });
}

async function setMediaMode(value: string) {
  mediaMode.value = value;
  await apply({ mediaMode: value });
}

async function setVolumePercent(value: number) {
  volume.value = value;
  await playerStore.setVolume(value / 100);
  await apply({ volume: value / 100 });
}

async function setRate(value: number) {
  playbackRate.value = value;
  playerStore.setPlaybackRate(value);
  await apply({ playbackRate: value });
}

async function setRepeat(value: "off" | "one" | "queue") {
  repeatMode.value = value;
  await playerApi.setRepeat(value);
  await apply({ repeatMode: value });
}

async function setAutoResume(value: string) {
  autoResume.value = value;
  await apply({ autoResume: value });
}

async function toggleKeepRate() {
  keepRateOnTrackChange.value = !keepRateOnTrackChange.value;
  await apply({ keepRateOnTrackChange: keepRateOnTrackChange.value });
}

async function setSleepFade(value: number) {
  sleepFadeSec.value = value;
  await apply({ sleepFadeSec: Number(value) || 0 });
}

async function toggleLossless() {
  preferLossless.value = !preferLossless.value;
  await apply({ preferLossless: preferLossless.value });
}

async function setTimeoutSec(value: number) {
  requestTimeoutSec.value = value;
  await apply({ requestTimeoutSec: value });
}

async function toggleSubtitle() {
  subtitleEnabled.value = !subtitleEnabled.value;
  await apply({ subtitleEnabled: subtitleEnabled.value });
}

async function setSubtitleSize(value: number) {
  subtitleFontSize.value = Math.min(48, Math.max(12, value));
  await apply({ subtitleFontSize: subtitleFontSize.value });
}

async function setSubtitleOffset(value: number) {
  subtitleOffsetMs.value = Math.min(30000, Math.max(-30000, value));
  await apply({ subtitleOffsetMs: subtitleOffsetMs.value });
}

async function setSubtitleOpacity(value: number) {
  subtitleBgOpacity.value = Math.min(100, Math.max(0, value));
  await apply({ subtitleBgOpacity: subtitleBgOpacity.value / 100 });
}

async function setCacheLimit(value: number) {
  cacheLimitMB.value = value;
  await apply({ cacheLimitMB: value });
}

async function toggleCoverProtection() {
  coverProtection.value = !coverProtection.value;
  await apply({ coverProtection: coverProtection.value });
}

async function toggleHistory() {
  historyEnabled.value = !historyEnabled.value;
  await apply({ historyEnabled: historyEnabled.value });
}

async function refreshCache() {
  try {
    const [bytes, dir] = await settings.cacheUsage();
    cacheBytes.value = bytes;
    cachePath.value = dir;
  } catch {
    cacheBytes.value = 0;
  }
}

async function clearCache() {
  cacheBusy.value = true;
  cacheMessage.value = "";
  try {
    await settings.clearCache();
    await refreshCache();
    cacheMessage.value = "缓存已清理";
  } catch (err) {
    cacheMessage.value = userMessage(err);
  } finally {
    cacheBusy.value = false;
  }
}

async function clearSearchHistory() {
  privacyMessage.value = "";
  try {
    localStorage.removeItem("orcawave.recentSearches");
    privacyMessage.value = "搜索历史已清空";
  } catch {
    privacyMessage.value = "搜索历史清空失败";
  }
}

async function clearPlayHistory() {
  privacyMessage.value = "";
  try {
    await playerApi.clearHistory();
    privacyMessage.value = "播放历史已清空";
  } catch (err) {
    privacyMessage.value = userMessage(err);
  }
}

onMounted(async () => {
  applySettings(await settingsStore.load());

  void refreshCache();
  try {
    appVersion.value = await settings.version();
    appDataDir.value = await settings.appDataDir();
  } catch {
    appVersion.value = "";
  }

  markTargetLoading.value = true;
  try {
    const target = await library.defaultMarkTargetPlaylist(baseUrl.value);
    markTargetPlaylist.value = target.name || target.id;
  } catch {
    // 未登录或上游不可用时保持空态，不阻塞设置页加载
    markTargetPlaylist.value = "";
  } finally {
    markTargetLoading.value = false;
  }

  try {
    const [name, password] = await settings.loadCredentials();
    if (name) {
      accountName.value = name;
      accountPassword.value = password;
      accountSignedIn.value = true;
    }
  } catch {
    accountSignedIn.value = false;
  }
});

async function signIn() {
  const name = accountName.value.trim();
  if (!name) {
    accountMessage.value = "请输入用户名";
    return;
  }
  accountBusy.value = true;
  accountMessage.value = "";
  try {
    const account = await library.verifyCredentials(
      baseUrl.value.trim() || "https://api.asmr.one",
      name,
      accountPassword.value,
    );
    await settings.saveCredentials(name, accountPassword.value);
    accountSignedIn.value = true;
    accountGroup.value = account.group || "";
    accountMessage.value = account.name ? `登录成功：${account.name}` : "登录成功";
  } catch (err) {
    accountSignedIn.value = false;
    accountMessage.value = userMessage(err);
  } finally {
    accountBusy.value = false;
  }
}

async function signOut() {
  accountBusy.value = true;
  accountMessage.value = "";
  try {
    await settings.clearCredentials();
    accountName.value = "";
    accountPassword.value = "";
    accountSignedIn.value = false;
    accountGroup.value = "";
    accountMessage.value = "已退出，回到访客账号";
  } catch (err) {
    accountMessage.value = userMessage(err);
  } finally {
    accountBusy.value = false;
  }
}

async function saveConnection() {
  saveError.value = "";
  try {
    await settingsStore.update({
      baseUrl: baseUrl.value.trim() || "https://api.asmr.one",
      proxyUrl: proxyUrl.value.trim(),
    });
  } catch (err) {
    saveError.value = userMessage(err);
    return;
  }
  saved.value = true;
  window.setTimeout(() => (saved.value = false), 1400);
}

async function checkHealth() {
  checking.value = true;
  healthMessage.value = "";
  try {
    await library.health(baseUrl.value.trim() || "https://api.asmr.one");
    healthMessage.value = "连接正常";
  } catch (err) {
    healthMessage.value = userMessage(err);
  } finally {
    checking.value = false;
  }
}
</script>

<template>
  <div class="flex h-full min-h-0">
    <nav
      class="flex w-[184px] shrink-0 flex-col gap-0.5 overflow-y-auto py-5 pl-[var(--pad-page-x)]"
      style="border-right: 1px solid var(--color-border)"
    >
      <button
        v-for="section in sections"
        :key="section.key"
        type="button"
        class="rounded-[8px] px-3 py-2 text-left text-[13px] transition-colors"
        :style="
          activeSection === section.key
            ? 'background: var(--bg-elev-2); color: var(--text-1)'
            : 'background: transparent; color: var(--text-2)'
        "
        @click="activeSection = section.key"
      >
        {{ section.label }}
      </button>
    </nav>

    <div class="min-w-0 flex-1 overflow-y-auto px-[var(--pad-page-x)] py-[var(--pad-page-y)]">
      <div class="max-w-[560px]">
        <div class="flex items-center gap-3">
          <h1 class="text-[19px] font-semibold" style="color: var(--text-1)">
            {{ sections.find((s) => s.key === activeSection)?.label }}
          </h1>
          <span v-if="saved" class="text-[12px]" style="color: var(--ok)">已保存</span>
          <span v-if="saveError" class="text-[12px]" style="color: var(--err)">{{ saveError }}</span>
        </div>
        <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">所有修改即时生效。</p>

        <!-- 通用 -->
        <section v-if="activeSection === 'general'" class="mt-5 flex flex-col gap-5">
          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">站点地址</label>
            <div class="mt-1 flex items-center gap-2">
              <input
                v-model="baseUrl"
                type="text"
                class="min-w-0 flex-1 rounded-[8px] px-3 py-2 text-[13px] outline-none"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-1)"
              />
              <button
                type="button"
                class="shrink-0 rounded-[8px] px-4 py-1.5 text-[12.5px]"
                style="background: var(--grad); color: #fff"
                @click="saveConnection"
              >
                保存
              </button>
              <button
                type="button"
                class="shrink-0 rounded-[8px] px-4 py-1.5 text-[12.5px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                @click="checkHealth"
              >
                {{ checking ? "检测中…" : "检测" }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              默认 https://api.asmr.one，修改后需重新检测连通性。
            </p>
            <p v-if="healthMessage" class="mt-1 text-[11.5px]" style="color: var(--text-3)">{{ healthMessage }}</p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">界面语言</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="option in languageOptions"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  language === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setLanguage(option.key)"
              >
                {{ option.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              影响标签、社团与声优名称的显示语言。
            </p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">主题</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="option in themeOptions"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  theme === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setTheme(option.key)"
              >
                {{ option.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              深色为默认主题；「跟随系统」会随系统深浅色自动切换。
            </p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">启动时显示</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="option in startPageOptions"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  startPage === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setStartPage(option.key)"
              >
                {{ option.label }}
              </button>
            </div>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">关闭行为</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="option in closeBehaviorOptions"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  closeBehavior === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setCloseBehavior(option.key)"
              >
                {{ option.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              托盘模式为 P1 能力，当前版本关闭窗口即退出应用。
            </p>
          </div>
        </section>

        <!-- 播放 -->
        <section v-else-if="activeSection === 'playback'" class="mt-5 flex flex-col gap-5">
          <div>
            <div class="flex items-center justify-between">
              <label class="text-[12.5px]" style="color: var(--text-2)">默认音量</label>
              <span class="text-[12px]" style="color: var(--text-3)">{{ volume }}%</span>
            </div>
            <input
              :value="volume"
              type="range"
              min="0"
              max="100"
              step="5"
              class="mt-2 w-full"
              @input="setVolumePercent(Number(($event.target as HTMLInputElement).value))"
            />
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">本地持久化，新播放与当前播放同步。</p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">默认速度</label>
            <div class="mt-1 flex flex-wrap gap-2">
              <button
                v-for="rate in [0.75, 0.85, 1, 1.1, 1.25, 1.5, 2]"
                :key="rate"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  playbackRate === rate
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setRate(rate)"
              >
                {{ rate }}×
              </button>
            </div>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">播放模式</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="option in repeatOptions"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  repeatMode === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setRepeat(option.key as 'off' | 'one' | 'queue')"
              >
                {{ option.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">默认顺序播放，不循环。</p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">自动续播</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="option in autoResumeOptions"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  autoResume === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setAutoResume(option.key)"
              >
                {{ option.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              控制打开作品时是否恢复上次断点；关闭则始终从头播放。
            </p>
          </div>

          <div class="flex items-center justify-between">
            <div>
              <p class="text-[12.5px]" style="color: var(--text-2)">切歌时保留速度</p>
              <p class="text-[11.5px]" style="color: var(--text-3)">关闭后每次切歌重置为 1×。</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="keepRateOnTrackChange ? 'true' : 'false'"
              aria-label="切歌时保留速度"
              class="h-6 w-11 rounded-full transition-colors"
              :style="keepRateOnTrackChange ? 'background: var(--grad)' : 'background: var(--bg-elev-2)'"
              @click="toggleKeepRate"
            >
              <span
                class="block h-5 w-5 rounded-full bg-white transition-transform"
                :style="{ transform: keepRateOnTrackChange ? 'translateX(22px)' : 'translateX(2px)' }"
              ></span>
            </button>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">媒体模式</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="mode in [
                  { key: 'proxy', label: '代理（推荐）' },
                  { key: 'direct', label: '直连' },
                ]"
                :key="mode.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  mediaMode === mode.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setMediaMode(mode.key)"
              >
                {{ mode.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              代理模式下音频与封面都经 Go 侧转发，凭据不会进入前端。
            </p>
          </div>

          <div class="flex items-center justify-between">
            <div>
              <p class="text-[12.5px]" style="color: var(--text-2)">优先无损音轨</p>
              <p class="text-[11.5px]" style="color: var(--text-3)">开启后优先选择 flac，否则优先 mp3。</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="preferLossless ? 'true' : 'false'"
              aria-label="优先无损音轨"
              class="h-6 w-11 rounded-full transition-colors"
              :style="preferLossless ? 'background: var(--grad)' : 'background: var(--bg-elev-2)'"
              @click="toggleLossless"
            >
              <span
                class="block h-5 w-5 rounded-full bg-white transition-transform"
                :style="{ transform: preferLossless ? 'translateX(22px)' : 'translateX(2px)' }"
              ></span>
            </button>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">睡眠淡出（秒）</label>
            <input
              :value="sleepFadeSec"
              type="number"
              min="0"
              max="120"
              class="mt-1 w-28 rounded-[8px] px-3 py-2 text-[13px] outline-none"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-1)"
              @change="setSleepFade(Number(($event.target as HTMLInputElement).value))"
            />
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              睡眠定时结束前用该时长线性降低音量，0 表示直接暂停。
            </p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">默认收藏目标歌单</label>
            <div class="mt-1 flex items-center gap-2">
              <input
                v-model="markTargetPlaylist"
                type="text"
                readonly
                placeholder="未登录或尚未创建收藏歌单"
                class="min-w-0 flex-1 rounded-[8px] px-3 py-2 text-[13px] outline-none"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              />
              <span class="shrink-0 text-[11.5px]" style="color: var(--text-3)">
                {{ markTargetLoading ? "读取中…" : "只读" }}
              </span>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              由站点 get-default-mark-target-playlist 返回，收藏会落入该歌单；访客账号为 __SYS_PLAYLIST_MARKED。
            </p>
          </div>
        </section>

        <!-- 字幕 -->
        <section v-else-if="activeSection === 'subtitle'" class="mt-5 flex flex-col gap-5">
          <div class="flex items-center justify-between">
            <div>
              <p class="text-[12.5px]" style="color: var(--text-2)">默认显示字幕</p>
              <p class="text-[11.5px]" style="color: var(--text-3)">作品带字幕文件时自动加载并显示。</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="subtitleEnabled ? 'true' : 'false'"
              aria-label="默认显示字幕"
              class="h-6 w-11 rounded-full transition-colors"
              :style="subtitleEnabled ? 'background: var(--grad)' : 'background: var(--bg-elev-2)'"
              @click="toggleSubtitle"
            >
              <span
                class="block h-5 w-5 rounded-full bg-white transition-transform"
                :style="{ transform: subtitleEnabled ? 'translateX(22px)' : 'translateX(2px)' }"
              ></span>
            </button>
          </div>

          <div>
            <div class="flex items-center justify-between">
              <label class="text-[12.5px]" style="color: var(--text-2)">字号</label>
              <span class="text-[12px]" style="color: var(--text-3)">{{ subtitleFontSize }}px</span>
            </div>
            <input
              :value="subtitleFontSize"
              type="range"
              min="12"
              max="48"
              step="1"
              class="mt-2 w-full"
              @input="setSubtitleSize(Number(($event.target as HTMLInputElement).value))"
            />
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">默认 22px，沉浸播放页即时同步。</p>
          </div>

          <div>
            <div class="flex items-center justify-between">
              <label class="text-[12.5px]" style="color: var(--text-2)">时间偏移</label>
              <span class="text-[12px]" style="color: var(--text-3)">{{ subtitleOffsetMs }}ms</span>
            </div>
            <input
              :value="subtitleOffsetMs"
              type="range"
              min="-5000"
              max="5000"
              step="100"
              class="mt-2 w-full"
              @input="setSubtitleOffset(Number(($event.target as HTMLInputElement).value))"
            />
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              正值让字幕提前出现，负值延后；作用于全部 Track。
            </p>
          </div>

          <div>
            <div class="flex items-center justify-between">
              <label class="text-[12.5px]" style="color: var(--text-2)">背景透明度</label>
              <span class="text-[12px]" style="color: var(--text-3)">{{ subtitleBgOpacity }}%</span>
            </div>
            <input
              :value="subtitleBgOpacity"
              type="range"
              min="0"
              max="100"
              step="5"
              class="mt-2 w-full"
              @input="setSubtitleOpacity(Number(($event.target as HTMLInputElement).value))"
            />
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">字幕条底色不透明度，0 表示完全透明。</p>
          </div>
        </section>

        <!-- 网络 -->
        <section v-else-if="activeSection === 'network'" class="mt-5 flex flex-col gap-5">
          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">网络代理</label>
            <div class="mt-1 flex gap-2">
              <input
                v-model="proxyUrl"
                type="text"
                placeholder="socks5://127.0.0.1:7890"
                class="min-w-0 flex-1 rounded-[8px] px-3 py-2 text-[13px] outline-none"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-1)"
              />
              <button
                type="button"
                class="shrink-0 rounded-[8px] px-3 py-1.5 text-[12.5px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                @click="proxyUrl = ''"
              >
                直连
              </button>
            </div>
            <div class="mt-1 flex gap-2">
              <button
                v-for="preset in proxyPresets"
                :key="preset.key"
                type="button"
                class="rounded-[8px] px-2.5 py-1 text-[11.5px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
                @click="proxyUrl = preset.key"
              >
                {{ preset.label }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              留空表示直连，支持 http/https/socks5/socks5h；代理不可达时自动回退直连。
            </p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">请求超时</label>
            <div class="mt-1 flex gap-2">
              <button
                v-for="sec in timeoutOptions"
                :key="sec"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  requestTimeoutSec === sec
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setTimeoutSec(sec)"
              >
                {{ sec }}s
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              默认 15s，修改后立即作用于后续请求，已建立的连接会被丢弃重建。
            </p>
          </div>

          <div class="flex items-center gap-2">
            <button
              type="button"
              class="rounded-[8px] px-4 py-1.5 text-[13px]"
              style="background: var(--grad); color: #fff"
              @click="saveConnection"
            >
              保存代理
            </button>
            <button
              type="button"
              class="rounded-[8px] px-4 py-1.5 text-[13px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              @click="checkHealth"
            >
              {{ checking ? "检测中…" : "连接测试" }}
            </button>
            <span v-if="healthMessage" class="text-[12px]" style="color: var(--text-3)">{{ healthMessage }}</span>
          </div>
        </section>

        <!-- 缓存 -->
        <section v-else-if="activeSection === 'cache'" class="mt-5 flex flex-col gap-5">
          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">缓存目录</label>
            <p
              class="mt-1 break-all rounded-[8px] px-3 py-2 text-[12px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
            >
              {{ cachePath || appDataDir || "读取中…" }}
            </p>
          </div>

          <div class="flex items-center justify-between">
            <div>
              <p class="text-[12.5px]" style="color: var(--text-2)">已使用</p>
              <p class="text-[11.5px]" style="color: var(--text-3)">封面、字幕与媒体缓冲区占用</p>
            </div>
            <span class="text-[13px]" style="color: var(--text-1)">{{ cacheUsageText }}</span>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">缓存上限</label>
            <div class="mt-1 flex flex-wrap gap-2">
              <button
                v-for="mb in cacheLimitOptions"
                :key="mb"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  cacheLimitMB === mb
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="setCacheLimit(mb)"
              >
                {{ mb >= 1024 ? `${mb / 1024} GB` : `${mb} MB` }}
              </button>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">默认 2GB，离线下载在后续里程碑开放。</p>
          </div>

          <div class="flex items-center gap-2">
            <button
              type="button"
              class="rounded-[8px] px-4 py-1.5 text-[13px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              :disabled="cacheBusy"
              @click="refreshCache"
            >
              刷新用量
            </button>
            <button
              type="button"
              class="rounded-[8px] px-4 py-1.5 text-[13px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--err); color: var(--err)"
              :disabled="cacheBusy"
              @click="clearCache"
            >
              {{ cacheBusy ? "清理中…" : "清理缓存" }}
            </button>
            <span v-if="cacheMessage" class="text-[12px]" style="color: var(--text-3)">{{ cacheMessage }}</span>
          </div>
        </section>

        <!-- 隐私 -->
        <section v-else-if="activeSection === 'privacy'" class="mt-5 flex flex-col gap-5">
          <div>
            <div class="flex items-center justify-between">
              <label class="text-[12.5px]" style="color: var(--text-2)">账号</label>
              <span v-if="accountSignedIn" class="flex items-center gap-1.5">
                <span
                  v-if="accountGroup"
                  class="rounded-full px-2 py-0.5 text-[11px]"
                  style="background: var(--bg-elev-2); color: var(--text-2)"
                  >{{ accountGroup }}</span
                >
                <span
                  class="rounded-full px-2 py-0.5 text-[11px]"
                  style="background: rgba(85,185,138,0.14); color: var(--ok)"
                  >已登录</span
                >
              </span>
              <span
                v-else
                class="rounded-full px-2 py-0.5 text-[11px]"
                style="background: var(--bg-elev-2); color: var(--text-3)"
                >访客</span
              >
            </div>
            <div class="mt-1 flex gap-2">
              <input
                v-model="accountName"
                type="text"
                placeholder="用户名"
                autocomplete="username"
                class="min-w-0 flex-1 rounded-[8px] px-3 py-2 text-[13px] outline-none"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-1)"
              />
              <input
                v-model="accountPassword"
                type="password"
                placeholder="密码"
                autocomplete="current-password"
                class="min-w-0 flex-1 rounded-[8px] px-3 py-2 text-[13px] outline-none"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-1)"
              />
            </div>
            <div class="mt-1 flex items-center gap-2">
              <button
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                style="background: var(--grad); color: #fff"
                :disabled="accountBusy"
                @click="signIn"
              >
                {{ accountBusy ? "处理中…" : "登录" }}
              </button>
              <button
                v-if="accountSignedIn"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                :disabled="accountBusy"
                @click="signOut"
              >
                退出登录
              </button>
              <span v-if="accountMessage" class="text-[11.5px]" style="color: var(--text-3)">{{ accountMessage }}</span>
            </div>
            <p class="mt-1 text-[11.5px]" style="color: var(--text-3)">
              凭据保存在系统钥匙串，收藏与歌单都归属该账号；留空则使用访客账号。
            </p>
          </div>

          <div class="flex items-center justify-between">
            <div>
              <p class="text-[12.5px]" style="color: var(--text-2)">封面保护</p>
              <p class="text-[11.5px]" style="color: var(--text-3)">窗口失焦时模糊封面，避免旁人看到内容。</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="coverProtection ? 'true' : 'false'"
              aria-label="封面保护"
              class="h-6 w-11 rounded-full transition-colors"
              :style="coverProtection ? 'background: var(--grad)' : 'background: var(--bg-elev-2)'"
              @click="toggleCoverProtection"
            >
              <span
                class="block h-5 w-5 rounded-full bg-white transition-transform"
                :style="{ transform: coverProtection ? 'translateX(22px)' : 'translateX(2px)' }"
              ></span>
            </button>
          </div>

          <div class="flex items-center justify-between">
            <div>
              <p class="text-[12.5px]" style="color: var(--text-2)">历史记录</p>
              <p class="text-[11.5px]" style="color: var(--text-3)">关闭后不再写入新的播放历史。</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="historyEnabled ? 'true' : 'false'"
              aria-label="历史记录"
              class="h-6 w-11 rounded-full transition-colors"
              :style="historyEnabled ? 'background: var(--grad)' : 'background: var(--bg-elev-2)'"
              @click="toggleHistory"
            >
              <span
                class="block h-5 w-5 rounded-full bg-white transition-transform"
                :style="{ transform: historyEnabled ? 'translateX(22px)' : 'translateX(2px)' }"
              ></span>
            </button>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
              @click="clearSearchHistory"
            >
              清理搜索历史
            </button>
            <button
              type="button"
              class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--err); color: var(--err)"
              @click="clearPlayHistory"
            >
              清空播放历史
            </button>
            <span v-if="privacyMessage" class="text-[11.5px]" style="color: var(--text-3)">{{ privacyMessage }}</span>
          </div>

          <div
            class="rounded-[10px] px-4 py-3 text-[12px]"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
          >
            本应用不采集收听行为以外的个人信息；收听里程碑事件仅按站点现有接口上报，用于个性化推荐。
          </div>
        </section>

        <!-- 快捷键 -->
        <section v-else-if="activeSection === 'shortcuts'" class="mt-5 flex flex-col gap-2">
          <div
            v-for="item in shortcuts"
            :key="item.keys"
            class="flex items-center justify-between rounded-[8px] px-3 py-2 text-[12.5px]"
            style="background: var(--bg-elev-1); border: 1px solid var(--stroke)"
          >
            <span style="color: var(--text-2)">{{ item.label }}</span>
            <span class="font-mono text-[11.5px]" style="color: var(--text-3)">{{ item.keys }}</span>
          </div>
          <p class="mt-2 text-[11.5px]" style="color: var(--text-3)">自定义快捷键为 P1 能力，当前版本提供固定键位。</p>
        </section>

        <!-- 关于 -->
        <section v-else class="mt-5 flex flex-col gap-4">
          <div class="flex flex-col gap-1">
            <p class="text-[13px]" style="color: var(--text-1)">OrcaWave Desktop {{ appVersion || "—" }}</p>
            <p class="text-[11.5px]" style="color: var(--text-3)">
              基于 asmr.one 公开接口的第三方桌面客户端，与站点官方无关。
            </p>
          </div>

          <div>
            <label class="text-[12.5px]" style="color: var(--text-2)">外观</label>
            <div class="mt-1 flex flex-wrap gap-2">
              <button
                v-for="scale in fontScaleOptions"
                :key="scale"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  appearanceStore.fontScale === scale
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="appearanceStore.update({ fontScale: scale })"
              >
                {{ scale }}%
              </button>
              <button
                v-for="option in [{ key: 'cozy', label: '舒适' }, { key: 'compact', label: '紧凑' }]"
                :key="option.key"
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                :style="
                  appearanceStore.density === option.key
                    ? 'background: rgba(146,119,232,0.12); color: var(--theme-1); border: 1px solid rgba(146,119,232,0.3)'
                    : 'background: var(--bg-elev-1); color: var(--text-2); border: 1px solid var(--stroke)'
                "
                @click="appearanceStore.update({ density: option.key as 'cozy' | 'compact' })"
              >
                {{ option.label }}
              </button>
              <button
                type="button"
                class="rounded-[8px] px-3 py-1.5 text-[12.5px]"
                style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-2)"
                @click="appearanceStore.update({ motion: !appearanceStore.motion })"
              >
                动效{{ appearanceStore.motion ? "开" : "关" }}
              </button>
            </div>
          </div>

          <div class="flex flex-col gap-1 text-[12px]" style="color: var(--text-2)">
            <span>数据源：{{ baseUrl || "https://api.asmr.one" }}</span>
            <span class="break-all" style="color: var(--text-3)">数据目录：{{ appDataDir || "—" }}</span>
            <span style="color: var(--text-3)">许可证：MIT</span>
            <span style="color: var(--text-3)">所有内容版权归原作社团与声优所有，请通过站点支持创作者。</span>
          </div>

          <div class="flex items-center gap-2">
            <button
              type="button"
              class="rounded-[8px] px-4 py-1.5 text-[13px]"
              style="background: var(--bg-elev-1); border: 1px solid var(--stroke); color: var(--text-3)"
              disabled
            >
              检查更新（后续版本）
            </button>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>