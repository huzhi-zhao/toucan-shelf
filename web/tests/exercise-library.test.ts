import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { LibraryExerciseSchema } from "@/types/proto/api/v1/planner_service_pb";
import { type ExerciseGuide, groupGuides, guideMatches, guideOfExercise } from "@/utils/exerciseLibrary";

const guide = (title: string, group: string, status = "candidate"): ExerciseGuide => ({
  name: `memos/${title}`,
  title,
  group,
  aliases: [],
  category: "strength",
  locations: [],
  equipment: [],
  status,
  summary: "",
  sourceUrl: "",
});

describe("exercise library", () => {
  it("reads a library entry as a guide, a missing status as candidate", () => {
    const entry = create(LibraryExerciseSchema, {
      doc: "memos/a",
      name: "Hip thrust",
      aliases: ["臀推"],
      category: "strength",
      group: "腿臀",
    });
    expect(guideOfExercise(entry)).toMatchObject({
      name: "memos/a",
      title: "Hip thrust",
      aliases: ["臀推"],
      group: "腿臀",
      status: "candidate",
    });
  });

  it("matches a search against the name or an alias, ignoring case", () => {
    const row = { ...guide("Single-arm row", "拉"), aliases: ["单臂划船"] };
    expect(guideMatches(row, "划船")).toBe(true);
    expect(guideMatches(row, "SINGLE-ARM")).toBe(true);
    expect(guideMatches(row, "深蹲")).toBe(false);
    expect(guideMatches(row, "  ")).toBe(true);
  });

  it("orders the known groups first, other groups after, ungrouped last", () => {
    const groups = groupGuides([
      guide("卷腹", "核心"),
      guide("热身", ""),
      guide("划船", "拉"),
      guide("臀推", "腿臀"),
      guide("拉伸", "放松"),
      guide("深蹲", "腿臀"),
    ]);
    expect(groups.map((x) => x.group)).toEqual(["腿臀", "拉", "核心", "放松", ""]);
    expect(groups[0].guides).toHaveLength(2);
  });

  it("puts the exercises to avoid last within a group", () => {
    const [legs] = groupGuides([guide("A 深蹲", "腿臀", "avoid"), guide("B 臀推", "腿臀", "selected"), guide("C 腿弯举", "腿臀")]);
    expect(legs.guides.map((x) => x.title)).toEqual(["B 臀推", "C 腿弯举", "A 深蹲"]);
  });
});
