// One place the UI reaches the Go side from, so a regenerated binding path
// changes here only.
export { AppService } from "../../bindings/github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App";
// The production build generates the models as TypeScript interfaces
// (`wails3 generate bindings -i`, set in build/Taskfile.yml), so they are
// types only: build plain objects, never `new Guild(...)`.
import type { Config as GoConfig, Guild } from "../../bindings/github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/config/models.js";
export type { Guild };
export type { AppInfo } from "../../bindings/github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/models.js";
export type { Folder } from "../../bindings/github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/wowpaths/models.js";

// Go sends an empty list as null, so the generated Config types every list as
// `T[] | null`. The UI works on this version, made by normalize() where the
// config is loaded.
export type Config = Omit<GoConfig, "guilds" | "folders" | "wow_roots"> & {
  guilds: Guild[];
  folders: string[];
  wow_roots: string[];
};

export function normalize(c: GoConfig): Config {
  return { ...c, guilds: c.guilds ?? [], folders: c.folders ?? [], wow_roots: c.wow_roots ?? [] };
}

export const REGIONS = ["us", "eu", "kr", "tw"] as const;

export const CLIENTS_URL = "https://develop.battle.net/access/clients";

// A Go error reaches the UI as a rejected promise; show its message.
export function errText(e: unknown): string {
  if (e instanceof Error) return e.message;
  return String(e);
}
