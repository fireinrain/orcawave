import * as DownloadService from "../../bindings/orcawave/internal/app/downloadservice.js";
import * as LibraryService from "../../bindings/orcawave/internal/app/libraryservice.js";
import * as PlayerService from "../../bindings/orcawave/internal/app/playerservice.js";
import * as SettingsService from "../../bindings/orcawave/internal/app/settingsservice.js";
import type {
  Account,
  DownloadTab,
  DownloadTask,
  FavoriteStatus,
  HistoryEntry,
  ResumeEntry,
  OfflineWork,
  Page,
  PlayerState,
  Playlist,
  ProgressOption,
  ReviewInput,
  Settings,
  TaxonomyItem,
  Track,
  Work,
} from "./types";

import { useNoticeStore } from "../stores/notice";

function describeError(err: unknown): string {
  if (err instanceof Error) return err.message;
  return String(err);
}

async function guarded<T>(p: Promise<T>): Promise<T> {
  try {
    return await p;
  } catch (err) {
    const message = describeError(err);
    const notice = useNoticeStore();
    if (/status 429/i.test(message) || message.includes("请求过于频繁")) {
      notice.push("请求过于频繁，已自动退避重试，请稍后再试。", "warn", 6000);
    } else if (/status 5\d\d/i.test(message)) {
      notice.push("服务器暂时不可用，正在重试。", "error", 6000);
    }
    throw err;
  }
}

export const library = {
  listWorks(baseUrl: string, page = 1, pageSize = 20, order = "release", sort = "desc", subtitle = false) {
    return guarded(LibraryService.ListWorks(baseUrl, page, pageSize, order, sort, subtitle) as Promise<Page>);
  },
  search(baseUrl: string, keyword: string, page = 1, pageSize = 20, order = "release", sort = "desc", subtitle = false) {
    return guarded(LibraryService.Search(baseUrl, keyword, page, pageSize, order, sort, subtitle) as Promise<Page>);
  },
  recommend(baseUrl: string, recommenderUuid: string, keyword = "", page = 1, pageSize = 20, subtitle = false) {
    return guarded(
      LibraryService.Recommend(baseUrl, keyword, recommenderUuid, page, pageSize, subtitle) as Promise<Page>,
    );
  },
  popular(baseUrl: string, keyword = "", page = 1, pageSize = 20, subtitle = false) {
    return guarded(LibraryService.Popular(baseUrl, keyword, page, pageSize, subtitle) as Promise<Page>);
  },
  randomWork(baseUrl: string, seed = "", page = 1) {
    return LibraryService.RandomWork(baseUrl, seed, page) as Promise<Work>;
  },
  getWork(baseUrl: string, id: number) {
    return guarded(LibraryService.GetWork(baseUrl, id) as Promise<Work>);
  },
  getTracks(baseUrl: string, id: number) {
    return guarded(LibraryService.GetTracks(baseUrl, id) as Promise<Track[]>);
  },
  health(baseUrl: string) {
    return LibraryService.Health(baseUrl) as Promise<void>;
  },
  verifyCredentials(baseUrl: string, username: string, password: string) {
    return LibraryService.VerifyCredentials(baseUrl, username, password) as Promise<Account>;
  },
  favorites(baseUrl: string, page = 1, pageSize = 20) {
    return guarded(LibraryService.Favorites(baseUrl, page, pageSize) as Promise<Page>);
  },
  favoriteTimes() {
    return LibraryService.FavoriteTimes() as Promise<Record<string, string>>;
  },
  favoriteStatus(baseUrl: string, numericId: number) {
    return LibraryService.FavoriteStatus(baseUrl, numericId) as Promise<FavoriteStatus>;
  },
  setFavorite(baseUrl: string, numericId: number, favorite: boolean) {
    return LibraryService.SetFavorite(baseUrl, numericId, favorite) as Promise<void>;
  },
  playlists(baseUrl: string, filter = "all", page = 1, pageSize = 20) {
    return guarded(LibraryService.Playlists(baseUrl, filter, page, pageSize) as Promise<[Playlist[], number]>);
  },
  defaultMarkTargetPlaylist(baseUrl: string) {
    return guarded(LibraryService.DefaultMarkTargetPlaylist(baseUrl) as Promise<Playlist>);
  },
  playlistWorks(baseUrl: string, id: string, page = 1, pageSize = 20) {
    return guarded(LibraryService.PlaylistWorks(baseUrl, id, page, pageSize) as Promise<Page>);
  },
  createPlaylist(baseUrl: string, name: string, description = "", privacy = 0) {
    return LibraryService.CreatePlaylist(baseUrl, name, description, privacy) as Promise<string>;
  },
  editPlaylist(baseUrl: string, id: string, name: string, description = "", privacy = 0) {
    return LibraryService.EditPlaylist(baseUrl, id, name, description, privacy) as Promise<void>;
  },
  deletePlaylist(baseUrl: string, id: string) {
    return LibraryService.DeletePlaylist(baseUrl, id) as Promise<void>;
  },
  addWorksToPlaylist(baseUrl: string, id: string, numericIds: number[]) {
    return LibraryService.AddWorksToPlaylist(baseUrl, id, numericIds) as Promise<void>;
  },
  removeWorksFromPlaylist(baseUrl: string, id: string, numericIds: number[]) {
    return LibraryService.RemoveWorksFromPlaylist(baseUrl, id, numericIds) as Promise<void>;
  },
  taxonomies(baseUrl: string) {
    return LibraryService.Taxonomies(baseUrl) as Promise<[TaxonomyItem[], TaxonomyItem[], TaxonomyItem[]]>;
  },
  categoryWorks(
    baseUrl: string,
    kind: string,
    id: string,
    page = 1,
    pageSize = 20,
    order = "release",
    sort = "desc",
    subtitle = false,
  ) {
    return guarded(
      LibraryService.CategoryWorks(baseUrl, kind, id, page, pageSize, order, sort, subtitle) as Promise<Page>,
    );
  },
  progressOptions() {
    return LibraryService.ProgressOptions() as Promise<ProgressOption[]>;
  },
  updateReview(baseUrl: string, input: ReviewInput) {
    return LibraryService.UpdateReview(baseUrl, input) as Promise<void>;
  },
  clearReview(baseUrl: string, workId: number) {
    return LibraryService.ClearReview(baseUrl, workId) as Promise<void>;
  },
  feedback(baseUrl: string, event: string, workNo: string, recommenderUuid: string) {
    return guarded(LibraryService.Feedback(baseUrl, event, workNo, recommenderUuid) as Promise<void>);
  },
  neighbors(baseUrl: string, workNo: string, page = 1, pageSize = 20) {
    return guarded(LibraryService.Neighbors(baseUrl, workNo, page, pageSize) as Promise<Page>);
  },
};

export const player = {
  state() {
    return PlayerService.State() as Promise<PlayerState>;
  },
  playWork(baseUrl: string, numericId: number) {
    return PlayerService.PlayWork(baseUrl, numericId) as Promise<void>;
  },
  queue() {
    return PlayerService.Queue() as Promise<{ WorkID: string; WorkTitle: string; Title: string; Duration: number }[]>;
  },
  appendQueue(baseUrl: string, numericId: number) {
    return PlayerService.AppendQueue(baseUrl, numericId) as Promise<number>;
  },
  appendWorkTrack(baseUrl: string, numericId: number, trackIndex: number) {
    return PlayerService.AppendWorkTrack(baseUrl, numericId, trackIndex) as Promise<number>;
  },
  insertNextWorkTrack(baseUrl: string, numericId: number, trackIndex: number) {
    return PlayerService.InsertNextWorkTrack(baseUrl, numericId, trackIndex) as Promise<number>;
  },
  removeFromQueue(index: number) {
    return PlayerService.RemoveFromQueue(index) as Promise<number>;
  },
  moveInQueue(from: number, to: number) {
    return PlayerService.MoveInQueue(from, to) as Promise<number>;
  },
  clearQueue() {
    return PlayerService.ClearQueue() as Promise<void>;
  },
  clearUpcoming() {
    return PlayerService.ClearUpcoming() as Promise<number>;
  },
  playIndex(index: number) {
    return PlayerService.PlayIndex(index) as Promise<void>;
  },
  toggle() {
    return PlayerService.Toggle() as Promise<void>;
  },
  next() {
    return PlayerService.Next() as Promise<void>;
  },
  previous() {
    return PlayerService.Previous() as Promise<void>;
  },
  seek(seconds: number) {
    return PlayerService.Seek(seconds) as Promise<void>;
  },
  setVolume(v: number) {
    return PlayerService.SetVolume(v) as Promise<void>;
  },
  setRepeat(mode: "off" | "one" | "queue") {
    return PlayerService.SetRepeat(mode) as Promise<void>;
  },
  setSleepTimer(minutes: number, fadeSeconds: number) {
    return PlayerService.SetSleepTimer(minutes, fadeSeconds) as Promise<void>;
  },
  cancelSleepTimer() {
    return PlayerService.CancelSleepTimer() as Promise<void>;
  },
  updatePosition(seconds: number) {
    return PlayerService.UpdatePosition(seconds) as Promise<void>;
  },
  saveProgress(workId: string, numericId: number, trackIndex: number, positionMs: number) {
    return PlayerService.SaveProgress(workId, numericId, trackIndex, positionMs) as Promise<void>;
  },
  listResume(limit = 50) {
    return PlayerService.ListResume(limit) as unknown as Promise<ResumeEntry[]>;
  },
  deleteHistoryItem(id: number) {
    return PlayerService.DeleteHistoryItem(id) as Promise<void>;
  },
  listHistory(limit = 50) {
    return PlayerService.ListHistory(limit) as unknown as Promise<HistoryEntry[]>;
  },
  clearHistory() {
    return PlayerService.ClearHistory() as Promise<void>;
  },
  reportPlaybackError(code: string, playerState: string) {
    return PlayerService.ReportPlaybackError(code, playerState) as Promise<void>;
  },
};

export const settings = {
  load() {
    return SettingsService.Load() as Promise<Settings>;
  },
  save(next: Settings) {
    return SettingsService.Save(next) as Promise<void>;
  },
  loadCredentials() {
    return SettingsService.LoadCredentials() as Promise<[string, string]>;
  },
  saveCredentials(username: string, password: string) {
    return SettingsService.SaveCredentials(username, password) as Promise<void>;
  },
  clearCredentials() {
    return SettingsService.ClearCredentials() as Promise<void>;
  },
  cacheUsage() {
    return SettingsService.CacheUsage() as Promise<[number, string]>;
  },
  clearCache() {
    return SettingsService.ClearCache() as Promise<void>;
  },
  appDataDir() {
    return SettingsService.AppDataDir() as Promise<string>;
  },
  version() {
    return SettingsService.Version() as Promise<string>;
  },
};

export const downloads = {
  list(tab: DownloadTab) {
    return DownloadService.ListTasks(tab) as Promise<DownloadTask[]>;
  },
  enqueueWork(baseUrl: string, numericId: number, trackIds: string[] = []) {
    return DownloadService.EnqueueWork(baseUrl, numericId, trackIds) as Promise<number>;
  },
  pause(id: number) {
    return DownloadService.Pause(id) as Promise<void>;
  },
  resume(id: number) {
    return DownloadService.Resume(id) as Promise<void>;
  },
  retry(id: number) {
    return DownloadService.Retry(id) as Promise<void>;
  },
  cancel(id: number) {
    return DownloadService.Cancel(id) as Promise<void>;
  },
  removeTask(id: number, deleteFile: boolean) {
    return DownloadService.RemoveTask(id, deleteFile) as Promise<void>;
  },
  clearTasks(tab: DownloadTab, deleteFiles: boolean) {
    return DownloadService.ClearTasks(tab, deleteFiles) as Promise<void>;
  },
  openFileDir(id: number) {
    return DownloadService.OpenFileDir(id) as Promise<void>;
  },
  localLibrary() {
    return DownloadService.LocalLibrary() as Promise<OfflineWork[]>;
  },
  removeOfflineWork(workId: string, deleteFiles: boolean) {
    return DownloadService.RemoveOfflineWork(workId, deleteFiles) as Promise<void>;
  },
  revealDownloadDir() {
    return DownloadService.RevealDownloadDir() as Promise<void>;
  },
};