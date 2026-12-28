import { request } from "@/lib/api";

export interface DraftInfo {
  id: string;
  name: string;
  revision: number;
  updated: string;
  hasCover: boolean;
  copied: boolean;
}

export interface Opening { title: string; text: string }
export interface Entry extends Opening {
  origin: string;
  rules?: string;
  enabled: boolean;
  constant: boolean;
  keys: string[];
  folder: string;
}
export interface Decoration {
  title: string;
  enabled: boolean;
  kind: "badge" | "panel" | "fold" | "custom";
  tag: string;
  example: string;
  pattern: string;
  replacement: string;
}
export interface Parts {
  profile: boolean;
  cover: boolean;
  fields: boolean;
  book: boolean;
  openings: boolean;
  regex: boolean;
  extensions: boolean;
}
export type MaterialKind = "character" | "worldbook" | "draft";
export interface Material {
  name: string;
  characterName: string;
  creator: string;
  personal: boolean;
  entries: Entry[];
  openings: Opening[];
  warnings: string[];
}
export interface Manuscript {
  characterName: string;
  remix?: { id: string; name: string; creator: string; personal: boolean; parts: Parts };
  name: string;
  creator: string;
  notes: string;
  version: string;
  tags: string[];
  entries: Entry[];
  openings: Opening[];
  styles: Decoration[];
}
export type DownloadFormat = "json" | "png" | "st-json" | "st-png";
export type StudioAction = DownloadFormat | "preview" | "collect" | "cover";
export interface Draft extends DraftInfo { body: Manuscript }

const headers = { "Content-Type": "application/json" };
const url = (d: DraftInfo, action = "") => `/api/drafts/${encodeURIComponent(d.id)}${action}?revision=${d.revision}`;

export const drafts = {
  list: () => request<DraftInfo[]>("/api/drafts"),
  create: (characterId = "", original = false, parts?: Parts) => request<Draft>("/api/drafts", { method: "POST", headers, body: JSON.stringify({ characterId, original, parts }) }),
  material: (kind: MaterialKind, id: string, original: boolean, signal: AbortSignal) =>
    request<Material>(`/api/studio/materials/${kind}/${encodeURIComponent(id)}?original=${original}`, { signal }),
  saveBook: (d: DraftInfo, name: string, indexes: number[], confirmation = "") =>
    request<{ review: { fields: string[]; token: string } } | { id: string; name: string; duplicate: boolean }>(
      url(d, "/worldbook"), { method: "POST", headers, body: JSON.stringify({ name, indexes, confirmation }) }),
  get: (id: string) => request<Draft>("/api/drafts/" + encodeURIComponent(id)),
  save: (draft: Draft) => request<DraftInfo>(url(draft), { method: "PUT", headers, body: JSON.stringify(draft.body) }),
  remove: (d: DraftInfo) => request<void>(url(d), { method: "DELETE" }),
  cover: (d: DraftInfo) => url(d, "/cover"),
  setCover: (d: DraftInfo, data?: ArrayBuffer) => request<DraftInfo>(url(d, "/cover"), data ? { method: "PUT", body: data } : { method: "DELETE" }),
  collect: (d: DraftInfo) => request<{ name: string; duplicate: boolean }>(url(d, "/collect"), { method: "POST", headers }),
  async download(d: DraftInfo, format: DownloadFormat) {
    const response = await fetch(url(d, "/export") + "&format=" + format);
    if (!response.ok) {
      const payload = await response.json().catch(() => null);
      throw new Error(payload?.error || "导出失败");
    }
    const link = document.createElement("a");
    link.href = URL.createObjectURL(await response.blob());
    link.download = d.name.trim().replace(/[\\/:*?"<>|]/g, "_") + "." + format.replace(/^st-/, "");
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 30000);
  },
};

export function builtIn(entry: Entry) {
  return !!entry.origin && !/^\d+$/.test(entry.origin);
}

export function newEntry(title = "", text = ""): Entry {
  return { title, text, enabled: true, constant: true, folder: "", keys: [], origin: "" };
}

export function newStyle(): Decoration {
  return { title: "状态栏", tag: "status", example: "好感度 23\n心情 略有好奇", kind: "panel", enabled: true, pattern: "", replacement: "" };
}

// Estimate only the text the author can see. Tokenization varies across models.
export function estimate(text: string) {
  let ascii = 0;
  for (let i = 0; i < text.length; i++) if (text.charCodeAt(i) < 128) ascii++;
  return Math.ceil(ascii / 4 + text.length - ascii);
}
