export interface SubtitleCue {
  start: number;
  end: number;
  text: string;
}

function parseTimestamp(raw: string): number {
  const m = raw.trim().match(/(\d+):(\d+):(\d+)[,.]?(\d+)?/);
  if (m) {
    const fraction = m[4] ? Number(`0.${m[4]}`) : 0;
    return Number(m[1]) * 3600 + Number(m[2]) * 60 + Number(m[3]) + fraction;
  }
  const s = raw.trim().match(/(\d+):(\d+)[,.]?(\d+)?/);
  if (s) {
    const fraction = s[3] ? Number(`0.${s[3]}`) : 0;
    return Number(s[1]) * 60 + Number(s[2]) + fraction;
  }
  return -1;
}

export function parseSubtitles(content: string): SubtitleCue[] {
  const text = content.replace(/\r\n?/g, "\n").replace(/^\uFEFF/, "");
  const cues: SubtitleCue[] = [];

  const blocks = text.split(/\n{2,}/);
  for (const block of blocks) {
    const lines = block.split("\n").filter((l) => l.trim() !== "");
    if (!lines.length) continue;

    let timingIndex = -1;
    for (let i = 0; i < lines.length; i += 1) {
      if (lines[i].includes("-->")) {
        timingIndex = i;
        break;
      }
    }
    if (timingIndex < 0) continue;

    const parts = lines[timingIndex].split("-->");
    const start = parseTimestamp(parts[0] ?? "");
    const end = parseTimestamp((parts[1] ?? "").trim().split(/\s+/)[0] ?? "");
    if (start < 0 || end < 0 || end <= start) continue;

    const body = lines
      .slice(timingIndex + 1)
      .join("\n")
      .replace(/<[^>]+>/g, "")
      .trim();
    if (!body) continue;

    cues.push({ start, end, text: body });
  }
  return cues;
}

export function cueAt(cues: SubtitleCue[], time: number): SubtitleCue | null {
  if (!cues.length) return null;
  let lo = 0;
  let hi = cues.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const cue = cues[mid];
    if (time < cue.start) hi = mid - 1;
    else if (time >= cue.end) lo = mid + 1;
    else return cue;
  }
  return null;
}
