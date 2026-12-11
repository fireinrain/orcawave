const UUID_KEY = "orcawave.recommenderUuid";

// 站点推荐端点必须带 recommenderUuid（浏览器本地生成的 UUID，实测缺失会 401/400）。
// 这里同样本地生成一次并持久化，保证推荐与行为上报在多次打开间保持一致。
const FALLBACK_UUID = "39a0e99f-e693-4c96-82b3-9208e706afce";

function loadRecommenderUuid(): string {
  try {
    const existing = localStorage.getItem(UUID_KEY);
    if (existing) return existing;
    const generated = crypto.randomUUID();
    localStorage.setItem(UUID_KEY, generated);
    return generated;
  } catch {
    return FALLBACK_UUID;
  }
}

export const recommenderUuid = loadRecommenderUuid();