// 规格书 §17.1：前端按错误类型选择用户文案，
// 不把 Go 错误堆栈、完整 URL 或敏感查询内容直接展示给用户。
// 规格书 §17.2 的常见错误表格在此集中实现，页面只消费 userMessage(err)。
// 规则顺序即优先级：先匹配具体业务错误，再回落到通用网络/协议错误。

const FALLBACK = "操作失败，请重试。";

interface Rule {
  test: RegExp;
  message: string;
}

// 规格书 §17.1：后端通过 MarshalError 返回 {code, message, retryable, details}，
// 前端优先按 code 选文案；code 缺失时再回落到正则匹配，保证旧错误仍可用。
const CODE_MESSAGES: Record<string, string> = {
  NETWORK_UNAVAILABLE: "当前无法连接内容来源，请检查网络或代理设置后重试。",
  REQUEST_TIMEOUT: "请求超时，请重试。",
  AUTH_UNAUTHORIZED: "登录状态已失效，请重新登录。",
  AUTH_FORBIDDEN: "没有访问该内容的权限。",
  RESOURCE_NOT_FOUND: "内容不存在或已下架。",
  RATE_LIMITED: "请求过于频繁，请稍后重试。",
  SOURCE_SERVER_ERROR: "内容来源暂时不可用，请稍后重试。",
  SOURCE_PARSE_FAILED: "内容来源返回了无法识别的数据。",
  MEDIA_RESOURCE_EXPIRED: "播放地址已失效，请重新获取并播放。",
  MEDIA_FORMAT_UNSUPPORTED: "当前音频格式无法播放。",
  MEDIA_DECODE_FAILED: "音频解码失败，请重试或换一条音轨。",
  SUBTITLE_PARSE_FAILED: "字幕文件无法读取，请重新选择文件。",
  DATABASE_ERROR: "本地数据读取失败，已记录日志，未改动你的数据。",
  DISK_FULL: "缓存/下载空间不足，请打开缓存设置。",
};

interface StructuredError {
  code?: unknown;
  message?: unknown;
  retryable?: unknown;
}

function structuredOf(err: unknown): StructuredError | null {
  if (!err || typeof err !== "object") return null;
  const cause = (err as { cause?: unknown }).cause;
  if (cause && typeof cause === "object") {
    const c = cause as StructuredError;
    if (typeof c.code === "string") return c;
    // 多返回值场景下 cause 是数组
    if (Array.isArray(cause)) {
      for (const item of cause) {
        if (item && typeof item === "object" && typeof (item as StructuredError).code === "string") {
          return item as StructuredError;
        }
      }
    }
  }
  if (typeof (err as StructuredError).code === "string") return err as StructuredError;
  return null;
}

function errorCode(err: unknown): string | null {
  const s = structuredOf(err);
  return s && typeof s.code === "string" ? s.code : null;
}

const PATTERNS: Rule[] = [
  { test: /用户名或密码错误|empty username/i, message: "用户名或密码错误，请重新输入。" },
  { test: /no space left|disk full|ENOSPC/i, message: "磁盘空间不足，请清理缓存或下载目录后重试。" },
  { test: /permission denied|EACCES|operation not permitted/i, message: "没有写入权限，请检查目录权限后重试。" },
  { test: /下载目录不存在|dir not configured|创建下载目录失败/i, message: "下载目录不可用，请在设置中重新选择目录。" },
  { test: /未提供可下载地址/i, message: "该音轨没有提供下载地址。" },
  { test: /不是音频|non-audio/i, message: "内容来源返回的不是音频文件，已丢弃。" },
  { test: /不支持断点续传/i, message: "内容来源不支持断点续传，请重新下载。" },
  { test: /校验失败|不完整文件|truncated/i, message: "下载文件不完整，已丢弃，请重试。" },
  { test: /rename|重命名失败/i, message: "保存文件失败，请检查下载目录。" },
  { test: /打开临时文件失败|写入文件失败|关闭临时文件失败/i, message: "写入下载文件失败，请检查磁盘空间与目录权限。" },
  { test: /delete file/i, message: "删除文件失败，请检查文件是否被占用。" },
  { test: /配置代理失败/i, message: "代理配置无效，请检查代理地址。" },
  { test: /构建下载请求失败/i, message: "下载请求无法构建，请重试。" },
  { test: /任务已?完成|already completed/i, message: "该任务已经完成。" },
  { test: /cannot modify system playlist/i, message: "系统歌单不支持修改。" },
  { test: /system playlist .*not found/i, message: "未找到对应的系统歌单。" },
  { test: /out of range/i, message: "该音轨不存在，可能已从来源移除。" },
  { test: /recommenderUuid/i, message: "推荐数据缺失，请稍后重试。" },
  { test: /no works returned/i, message: "内容来源没有返回作品数据。" },
  { test: /上游返回 404|上游返回 410/i, message: "内容不存在或已下架。" },
  { test: /上游返回 4\d\d/i, message: "内容来源拒绝了本次请求。" },
  { test: /上游返回 5\d\d/i, message: "内容来源暂时不可用，请稍后重试。" },
  { test: /status 401|unauthorized|token .*(expired|invalid)/i, message: "登录状态已失效，请重新登录。" },
  { test: /status 403|forbidden/i, message: "没有访问该内容的权限。" },
  { test: /status 404|not found/i, message: "内容不存在或已下架。" },
  { test: /status 429|too many requests|请求过于频繁|rate limit/i, message: "请求过于频繁，请稍后重试。" },
  { test: /status 5\d\d|server error|bad gateway|service unavailable/i, message: "内容来源暂时不可用，请稍后重试。" },
  { test: /timeout|timed out|deadline exceeded|请求超时/i, message: "请求超时，请重试。" },
  {
    test: /no such host|connection refused|connection reset|network is unreachable|dial tcp|proxyconnect|下载请求失败|EOF/i,
    message: "当前无法连接内容来源，请检查网络或代理设置后重试。",
  },
  { test: /expired|invalid signature|资源已失效/i, message: "播放地址已失效，请重新获取并播放。" },
  { test: /unsupported|not supported|无法播放/i, message: "当前音频格式无法播放。" },
  { test: /decode|解码/i, message: "音频解码失败，请重试或换一条音轨。" },
  { test: /subtitle.*(parse|read)|字幕.*(解析|读取)/i, message: "字幕文件无法读取，请重新选择文件。" },
  { test: /sqlite|database|本地数据/i, message: "本地数据读取失败，已记录日志，未改动你的数据。" },
  { test: /service not wired|not wired/i, message: "服务尚未就绪，请稍后重试。" },
  { test: /文件不存在|no such file/i, message: "文件不存在，可能已被移动或删除。" },
  { test: /unrecognized payload|invalid character|unmarshal|parse error/i, message: "内容来源返回了无法识别的数据。" },
];

const URL_RE = /(https?:\/\/[^\s"'<>]+)|((?:GET|POST|PUT|DELETE)\s+\/[\w\-./]+)/gi;

function sanitize(raw: string): string {
  return raw
    .replace(URL_RE, "")
    .replace(/^[\s:,-]+/, "")
    .replace(/\s{2,}/g, " ")
    .trim();
}

export function userMessage(err: unknown): string {
  const code = errorCode(err);
  if (code) {
    const mapped = CODE_MESSAGES[code];
    if (mapped) return mapped;
  }

  const raw = err instanceof Error ? err.message : typeof err === "string" ? err : "";
  if (!raw.trim()) return FALLBACK;

  for (const rule of PATTERNS) {
    if (rule.test.test(raw)) return rule.message;
  }

  const cleaned = sanitize(raw);
  if (!cleaned || cleaned.length > 120) return FALLBACK;
  return cleaned;
}

type ErrorActionTarget = "downloads" | "settings";

// 规格书 §17.2：不同错误对应不同的次级操作。
// 这里只映射已有页面能承接的操作，其余错误保持「仅重试」。
// 页面保存的是 userMessage 文案，因此同时匹配结构化 code 与文案本身。
export function errorAction(err: unknown): { label: string; target: ErrorActionTarget } | null {
  const code = errorCode(err);
  if (code === "DISK_FULL") return { label: "打开缓存设置", target: "settings" };
  if (code === "NETWORK_UNAVAILABLE") return { label: "查看缓存", target: "downloads" };

  const raw = err instanceof Error ? err.message : typeof err === "string" ? err : "";
  if (!raw.trim()) return null;

  if (/no space left|disk full|ENOSPC|磁盘空间不足|空间不足/i.test(raw)) {
    return { label: "打开缓存设置", target: "settings" };
  }

  if (
    /no such host|connection refused|connection reset|network is unreachable|dial tcp|proxyconnect|EOF|当前无法连接内容来源/i.test(
      raw,
    )
  ) {
    return { label: "查看缓存", target: "downloads" };
  }

  return null;
}

export function navigateErrorTarget(router: { push: (path: string) => unknown }, err: unknown) {
  const action = errorAction(err);
  if (!action) return;
  router.push(action.target === "downloads" ? "/downloads" : "/settings?section=cache");
}