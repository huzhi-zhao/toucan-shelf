import { Block, Link, List, ListItem, Navbar, NavbarBackLink, Page, Preloader, Searchbar, Segmented, SegmentedButton } from "konsta/react";
import { type FormEvent, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useExerciseLibrary } from "@/hooks/usePlannerQueries";
import {
  EXERCISE_CATEGORY_ORDER,
  EXERCISE_TABS,
  type ExerciseGuide,
  type ExerciseTab,
  groupGuides,
  guideInTab,
  guideMatches,
} from "@/utils/exerciseLibrary";
import SectionTitle from "../../components/SectionTitle";
import { COPY } from "../../copy";
import { useBack, useBackLabel, useGo } from "../../lib/nav";
import { docRoute, MOBILE_ROUTES } from "../../routes";

const L = COPY.exerciseLibrary;

/** One line under an exercise's name: aliases, where it can be done, status. */
function metaLine(guide: ExerciseGuide): string {
  return [
    guide.aliases.join(" · "),
    guide.locations.map((location) => L.locations[location] ?? location).join("、"),
    guide.status === "candidate" ? "" : (L.statuses[guide.status] ?? guide.status),
  ]
    .filter(Boolean)
    .join("  ·  ");
}

/**
 * The exercise library: the table synced from the knowledge base (requirement planner-agent-connector §2.2),
 * in three tabs by what a session is for (gym, strength at home, bedtime stretch and yoga; ADR 0026), and by category
 * and group inside a tab. Read-only: change the guide in the knowledge base and sync again. A tap opens the note
 * written for agents and a link to the guide; the 排法 button opens the planning conventions.
 */
export default function ExerciseLibraryPage() {
  const back = useBack(MOBILE_ROUTES.PLAN_SETTINGS);
  const backText = useBackLabel() ?? COPY.plannerSettings.title;
  const go = useGo();
  const { data, isPending } = useExerciseLibrary(true);
  const [params, setParams] = useSearchParams();
  const tabParam = params.get("tab");
  const tab: ExerciseTab = EXERCISE_TABS.includes(tabParam as ExerciseTab) ? (tabParam as ExerciseTab) : "gym";
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState("");

  // The tab lives in the URL so that coming back from a guide lands on the same tab.
  const selectTab = (next: ExerciseTab) => setParams({ tab: next }, { replace: true });

  const counts = useMemo(
    () => Object.fromEntries(EXERCISE_TABS.map((t) => [t, (data?.guides ?? []).filter((guide) => guideInTab(guide, t)).length])),
    [data],
  );

  const sections = useMemo(() => {
    const guides = (data?.guides ?? []).filter((guide) => guideInTab(guide, tab) && guideMatches(guide, query));
    const categories = [...new Set(guides.map((guide) => guide.category))].sort(
      (a, b) => rank(EXERCISE_CATEGORY_ORDER, a) - rank(EXERCISE_CATEGORY_ORDER, b),
    );
    return categories.map((category) => ({ category, groups: groupGuides(guides.filter((guide) => guide.category === category)) }));
  }, [data, tab, query]);

  const synced = data?.lastSyncTime ? L.syncedFrom(data.lastSyncTime.toLocaleString("zh-CN", { hour12: false })) : L.neverSynced;

  return (
    <Page className="pb-safe">
      <Navbar
        title={L.title}
        left={<NavbarBackLink text={backText} showText onClick={back} />}
        right={<Link onClick={() => go(MOBILE_ROUTES.PLAN_CONVENTIONS)}>{L.conventionsButton}</Link>}
      />
      <Block className="!mt-3 !mb-1 text-[13px] text-black/50 dark:text-white/50">
        <div>{synced}</div>
        <div>{L.readOnly}</div>
      </Block>
      <div className="px-4 pt-2">
        <Segmented strong>
          {EXERCISE_TABS.map((t) => (
            <SegmentedButton key={t} active={tab === t} onClick={() => selectTab(t)}>
              {L.tabs[t]}
              {data ? ` ${counts[t]}` : ""}
            </SegmentedButton>
          ))}
        </Segmented>
      </div>
      <div className="px-2">
        <Searchbar
          placeholder={COPY.checkIn.exercise.searchGuide}
          value={query}
          clearButton
          onInput={(event: FormEvent<HTMLInputElement>) => setQuery(event.currentTarget.value)}
          onClear={() => setQuery("")}
        />
      </div>

      {isPending ? (
        <div className="flex justify-center py-8">
          <Preloader />
        </div>
      ) : sections.length === 0 ? (
        <Block className="text-center text-black/40 dark:text-white/40">
          {(data?.guides ?? []).length === 0 ? L.empty : COPY.checkIn.exercise.noMatch}
        </Block>
      ) : (
        sections.map(({ category, groups }) => (
          <div key={category}>
            <SectionTitle>{L.categories[category] ?? category}</SectionTitle>
            {groups.map(({ group, guides }) => (
              <div key={group}>
                {group && <div className="px-4 pt-3 pb-1 text-[13px] text-black/45 dark:text-white/45">{group}</div>}
                <List strongIos insetIos dividersIos className="!my-0 !mb-2">
                  {guides.map((guide) => (
                    <ListItem
                      key={guide.name}
                      link
                      chevron={false}
                      title={
                        <span className={guide.status === "avoid" ? "text-black/35 dark:text-white/35" : undefined}>{guide.title}</span>
                      }
                      text={metaLine(guide) ? <span className="whitespace-normal">{metaLine(guide)}</span> : undefined}
                      onClick={() => setOpen(open === guide.name ? "" : guide.name)}
                      footer={open === guide.name ? <GuideDetail guide={guide} onOpenGuide={() => go(docRoute(guide.name))} /> : undefined}
                    />
                  ))}
                </List>
              </div>
            ))}
          </div>
        ))
      )}
    </Page>
  );
}

function rank(order: string[], value: string): number {
  const index = order.indexOf(value);
  return index < 0 ? order.length : index;
}

function GuideDetail({ guide, onOpenGuide }: { guide: ExerciseGuide; onOpenGuide: () => void }) {
  return (
    <div className="mt-2 space-y-2 whitespace-normal text-[13px] text-black/70 dark:text-white/70">
      {guide.equipment.length > 0 && (
        <div>
          <span className="text-black/45 dark:text-white/45">{L.equipment}：</span>
          {guide.equipment.join("、")}
        </div>
      )}
      {guide.summary && (
        <div>
          <div className="text-black/45 dark:text-white/45">{L.summary}</div>
          <div className="whitespace-pre-wrap">{guide.summary}</div>
        </div>
      )}
      <button
        type="button"
        className="text-primary"
        onClick={(event) => {
          event.stopPropagation();
          onOpenGuide();
        }}
      >
        {L.openGuide}
      </button>
    </div>
  );
}
