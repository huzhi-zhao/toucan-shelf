import type { LibraryExercise } from "@/types/proto/api/v1/planner_service_pb";

/**
 * The exercise library (requirement planner-agent-connector §2.2, ADR 0024): a table synced from the knowledge
 * base, one entry per exercise. The entry's guide document (`name`, `memos/{uid}`) is the exercise's identity; a
 * workout's exercise links it through `doc`. The fields are read-only in the app.
 */
export interface ExerciseGuide {
  /** The guide document, `memos/{uid}`. */
  name: string;
  /** The exercise's name as it is written in check-ins. */
  title: string;
  /** "" for most stretches and yoga poses. */
  group: string;
  /** Other names the exercise goes by, for search. */
  aliases: string[];
  category: string;
  /** "gym" and/or "bedroom". */
  locations: string[];
  equipment: string[];
  /** selected | preferred | candidate | avoid. */
  status: string;
  /** The note written for an agent; plain text or simple Markdown. */
  summary: string;
  sourceUrl: string;
}

/** An entry of the library as the app uses it. */
export function guideOfExercise(exercise: LibraryExercise): ExerciseGuide {
  return {
    name: exercise.doc,
    title: exercise.name,
    group: exercise.group,
    aliases: exercise.aliases,
    category: exercise.category,
    locations: exercise.locations,
    equipment: exercise.equipment,
    status: exercise.status || "candidate",
    summary: exercise.agentSummary,
    sourceUrl: exercise.sourceUrl,
  };
}

/** The categories in the order they are listed. */
export const EXERCISE_CATEGORY_ORDER = ["strength", "stretch", "yoga"];

/**
 * The tabs of the library page, by what a session is for (ADR 0026): the gym; strength at home; the bedtime
 * stretch and yoga at home. Derived from `locations` and `category`, not stored: an entry for both places
 * shows in both tabs.
 */
export const EXERCISE_TABS = ["gym", "homeStrength", "bedtime"] as const;
export type ExerciseTab = (typeof EXERCISE_TABS)[number];

/** Whether a guide belongs to a tab of the library page. */
export function guideInTab(guide: ExerciseGuide, tab: ExerciseTab): boolean {
  switch (tab) {
    case "gym":
      return guide.locations.includes("gym");
    case "homeStrength":
      return guide.locations.includes("bedroom") && guide.category === "strength";
    case "bedtime":
      return guide.locations.includes("bedroom") && guide.category !== "strength";
  }
}

/** The groups in the order they are listed; any other group comes after them, by name. */
export const EXERCISE_GROUP_ORDER = ["腿臀", "推", "拉", "核心"];

/** Whether a guide matches a search: its name or an alias contains the text, ignoring case. */
export function guideMatches(guide: ExerciseGuide, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return [guide.title, ...guide.aliases].some((text) => text.toLowerCase().includes(q));
}

/**
 * Guides by group, groups in EXERCISE_GROUP_ORDER then by name (no group last). Within a group the ones marked
 * "avoid" come last, then by name.
 */
export function groupGuides(guides: ExerciseGuide[]): { group: string; guides: ExerciseGuide[] }[] {
  const byGroup = new Map<string, ExerciseGuide[]>();
  for (const guide of guides) byGroup.set(guide.group, [...(byGroup.get(guide.group) ?? []), guide]);
  const rank = (group: string) => {
    const known = EXERCISE_GROUP_ORDER.indexOf(group);
    if (known >= 0) return known;
    return group ? EXERCISE_GROUP_ORDER.length : EXERCISE_GROUP_ORDER.length + 1;
  };
  const avoided = (guide: ExerciseGuide) => (guide.status === "avoid" ? 1 : 0);
  return [...byGroup.entries()]
    .sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b, "zh"))
    .map(([group, list]) => ({
      group,
      guides: [...list].sort((a, b) => avoided(a) - avoided(b) || a.title.localeCompare(b.title, "zh")),
    }));
}
