import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Block, Navbar, NavbarBackLink, Page, Preloader } from "konsta/react";
import MemoContent from "@/components/MemoContent";
import { useExerciseConventions } from "@/hooks/usePlannerQueries";
import { COPY } from "../../copy";
import { useBack, useBackLabel } from "../../lib/nav";
import { MOBILE_ROUTES } from "../../routes";

const L = COPY.exerciseLibrary;

/**
 * The planning conventions (requirement planner-agent-connector §2.3), rendered as Markdown. Opened from the
 * 排法 button of the exercise library page. Read-only, like the library: change them in the knowledge base and
 * sync again.
 */
export default function ExerciseConventionsPage() {
  const back = useBack(MOBILE_ROUTES.PLAN_LIBRARY);
  const backText = useBackLabel() ?? L.title;
  const { data: conventions, isPending } = useExerciseConventions(true);

  const synced = conventions?.syncTime
    ? L.syncedFrom(timestampDate(conventions.syncTime).toLocaleString("zh-CN", { hour12: false }))
    : L.neverSynced;

  return (
    <Page className="pb-safe">
      <Navbar title={L.conventions} left={<NavbarBackLink text={backText} showText onClick={back} />} />
      {isPending ? (
        <div className="flex justify-center py-8">
          <Preloader />
        </div>
      ) : !conventions?.content ? (
        <Block className="text-center text-black/40 dark:text-white/40">{L.noConventions}</Block>
      ) : (
        <>
          <Block className="!mt-3 !mb-1 text-[13px] text-black/50 dark:text-white/50">
            <div>{synced}</div>
            <div>{L.readOnly}</div>
          </Block>
          <div className="mx-4 mb-6 rounded-xl bg-white p-4 dark:bg-[#1c1c1e]">
            <MemoContent content={conventions.content} headingIdPrefix="conventions" density="reading" alwaysExpanded />
          </div>
        </>
      )}
    </Page>
  );
}
