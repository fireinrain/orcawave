export interface RankEntry {
  term: string;
  category: string;
  rank: number;
  rankDate: string;
}

export interface EditionEntry {
  lang: string;
  label: string;
  workNo: string;
}

export interface Work {
  id: string;
  numericId: number;
  title: string;
  circle: string;
  circleId: string;
  vas: string[];
  tags: string[];
  coverUrl: string;
  releaseDate: string;
  createDate: string;
  durationSec: number;
  hasSubtitle: boolean;
  rating: number;
  rateCount: number;
  myRating: number;
  reviewCount: number;
  dlCount: number;
  price: number;
  ageCategory: string;
  sourceType: string;
  nsfw: boolean;
  workNo: string;
  tagRefs: TaxonomyItem[];
  vaItems: TaxonomyItem[];
  rank: RankEntry[];
  editions: EditionEntry[];
  progress: string;
  progressLabel: string;
  reviewText: string;
}

export interface ProgressOption {
  value: string;
  label: string;
}

export interface ReviewInput {
  workId: number;
  rating: number | null;
  reviewText: string | null;
  progress: string | null;
}

export interface Track {
  id: string;
  workId: string;
  index: number;
  title: string;
  durationSec: number;
  mediaUrl: string;
  lowQualityUrl: string;
  downloadUrl: string;
  subtitleUrl: string;
  variant: "lossy" | "lossless";
  size: number;
}

export interface Page {
  works: Work[];
  page: number;
  pageSize: number;
  totalCount: number;
  hasMore: boolean;
}

export interface PlayerState {
  WorkID: string;
  WorkTitle: string;
  CoverURL: string;
  TrackIndex: number;
  TrackTitle: string;
  StreamURL: string;
  SubtitleURL: string;
  Duration: number;
  Position: number;
  Playing: boolean;
  Volume: number;
  Muted: boolean;
  Repeat: string;
  QueueLength: number;
  QueueIndex: number;
  SleepEndsAt: number;
  FadeSeconds: number;
}

export interface Account {
  name: string;
  group: string;
  logged: boolean;
}

export interface Settings {
  baseUrl: string;
  language: string;
  preferLossless: boolean;
  playbackRate: number;
  volume: number;
  mediaMode: string;
  sleepFadeSec: number;
  proxyUrl: string;
  historyEnabled: boolean;
  theme: string;
  startPage: string;
  closeBehavior: string;
  repeatMode: string;
  autoResume: string;
  keepRateOnTrackChange: boolean;
  subtitleEnabled: boolean;
  subtitleFontSize: number;
  subtitleOffsetMs: number;
  subtitleBgOpacity: number;
  requestTimeoutSec: number;
  cacheLimitMB: number;
  coverProtection: boolean;
}

export interface ResumeEntry {
  WorkID: string;
  NumericID: number;
  TrackIndex: number;
  PositionMS: number;
  Title: string;
  CoverURL: string;
  DurationMS: number;
  UpdatedAt: string;
}

export interface HistoryEntry {
  ID: number;
  WorkID: string;
  NumericID: number;
  Title: string;
  TrackIndex: number;
  PositionMS: number;
  PlayedAt: string;
}

export interface Playlist {
  id: string;
  name: string;
  description: string;
  privacy: number;
  worksCount: number;
  mainCoverUrl: string;
  updatedAt: string;
  isSystem: boolean;
}

export interface FavoriteStatus {
  favorite: boolean;
  playlistId: string;
}

export type TaxonomyKind = "tag" | "circle" | "va";

export interface TaxonomyItem {
  id: string;
  name: string;
  count: number;
  kind: TaxonomyKind;
}

export type DownloadTab = "active" | "completed" | "failed";

export type DownloadStatus =
  | "pending"
  | "running"
  | "paused"
  | "completed"
  | "failed"
  | "canceled";

export interface DownloadTask {
  id: number;
  workId: string;
  numericId: number;
  workTitle: string;
  trackId: string;
  trackIndex: number;
  trackTitle: string;
  fileName: string;
  filePath: string;
  totalBytes: number;
  downloadedBytes: number;
  progress: number;
  status: DownloadStatus;
  error: string;
  createdAt: string;
  updatedAt: string;
  exists: boolean;
}

export interface OfflineWork {
  workId: string;
  numericId: number;
  title: string;
  dirPath: string;
  trackCount: number;
  bytes: number;
  createdAt: string;
}
