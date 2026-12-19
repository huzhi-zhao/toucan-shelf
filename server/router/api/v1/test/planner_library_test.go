package test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	v1pb "github.com/usememos/memos/proto/gen/api/v1"
)

// The exercise library is a copy of the knowledge base synced by SyncPlannerLibrary: whole-list replace,
// idempotent, all or nothing. Requirement planner-agent-connector §2.2 to §2.4.
func TestSyncPlannerLibrary(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()
	user, err := ts.CreateRegularUser(ctx, "planner")
	require.NoError(t, err)
	other, err := ts.CreateRegularUser(ctx, "other")
	require.NoError(t, err)
	app := ts.CreateUserContext(ctx, user.ID)

	guide := func(ctx context.Context, title string) *v1pb.Memo {
		memo, err := ts.Service.CreateMemo(ctx, &v1pb.CreateMemoRequest{Memo: &v1pb.Memo{Content: "# " + title}})
		require.NoError(t, err)
		return memo
	}
	hipThrust, row, plank := guide(app, "臀推"), guide(app, "划船"), guide(app, "平板支撑")
	theirs := guide(ts.CreateUserContext(ctx, other.ID), "别人的")

	thrust := func() *v1pb.LibraryExercise {
		return &v1pb.LibraryExercise{
			Doc: hipThrust.Name, Name: "Hip thrust", Aliases: []string{"臀推"}, Category: "strength", Group: "腿臀",
			Locations: []string{"gym"}, Equipment: []string{"bench", "dumbbell"}, Status: "selected", AgentSummary: "顶峰收紧", ContentHash: "h1",
		}
	}
	rowEx := func() *v1pb.LibraryExercise {
		return &v1pb.LibraryExercise{Doc: row.Name, Name: "Row", Category: "strength", Group: "拉", Locations: []string{"gym"}, ContentHash: "h2"}
	}
	conventions := []*v1pb.PlannerConventions{{Domain: "workout", Content: "每周三次，不做深蹲", SourceUrls: []string{"/Health/习惯计划"}}}
	sync := func(dryRun bool, exercises ...*v1pb.LibraryExercise) (*v1pb.SyncPlannerLibraryResponse, error) {
		return ts.Service.SyncPlannerLibrary(app, &v1pb.SyncPlannerLibraryRequest{Exercises: exercises, Conventions: conventions, DryRun: dryRun})
	}
	names := func(refs []*v1pb.LibraryExerciseRef) []string {
		list := []string{}
		for _, ref := range refs {
			list = append(list, ref.Name)
		}
		return list
	}

	t.Run("creates, then reports the same request as unchanged", func(t *testing.T) {
		response, err := sync(false, thrust(), rowEx())
		require.NoError(t, err)
		require.Equal(t, []string{"Hip thrust", "Row"}, names(response.Created))
		require.Zero(t, response.Unchanged)

		response, err = sync(false, thrust(), rowEx())
		require.NoError(t, err)
		require.Empty(t, response.Created)
		require.Empty(t, response.Updated)
		require.Empty(t, response.Deleted)
		require.EqualValues(t, 2, response.Unchanged)
	})

	t.Run("lists with filters, without summaries unless asked", func(t *testing.T) {
		list, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{Group: "腿臀"})
		require.NoError(t, err)
		require.Len(t, list.Exercises, 1)
		require.Equal(t, hipThrust.Name, list.Exercises[0].Doc)
		require.Empty(t, list.Exercises[0].AgentSummary)
		require.NotNil(t, list.LastSyncTime)

		list, err = ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{Location: "gym", IncludeSummary: true})
		require.NoError(t, err)
		require.Len(t, list.Exercises, 2)
		for _, e := range list.Exercises {
			if e.Doc == hipThrust.Name {
				require.Equal(t, "顶峰收紧", e.AgentSummary)
			}
		}

		list, err = ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{Location: "bedroom"})
		require.NoError(t, err)
		require.Empty(t, list.Exercises)

		page, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{PageSize: 1})
		require.NoError(t, err)
		require.Len(t, page.Exercises, 1)
		require.NotEmpty(t, page.NextPageToken)
		next, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{PageSize: 1, PageToken: page.NextPageToken})
		require.NoError(t, err)
		require.Len(t, next.Exercises, 1)
		require.NotEqual(t, page.Exercises[0].Doc, next.Exercises[0].Doc)
		require.Empty(t, next.NextPageToken)
	})

	t.Run("batch get carries the summary and leaves out what is not in the library", func(t *testing.T) {
		got, err := ts.Service.BatchGetExercises(app, &v1pb.BatchGetExercisesRequest{Docs: []string{hipThrust.Name, plank.Name}})
		require.NoError(t, err)
		require.Len(t, got.Exercises, 1)
		require.Equal(t, "顶峰收紧", got.Exercises[0].AgentSummary)

		_, err = ts.Service.BatchGetExercises(app, &v1pb.BatchGetExercisesRequest{})
		requireCode(t, err, codes.InvalidArgument)
		tooMany := make([]string, 21)
		for i := range tooMany {
			tooMany[i] = hipThrust.Name
		}
		_, err = ts.Service.BatchGetExercises(app, &v1pb.BatchGetExercisesRequest{Docs: tooMany})
		requireCode(t, err, codes.InvalidArgument)
	})

	t.Run("serves the conventions", func(t *testing.T) {
		got, err := ts.Service.GetPlannerConventions(app, &v1pb.GetPlannerConventionsRequest{Domain: "workout"})
		require.NoError(t, err)
		require.Equal(t, "每周三次，不做深蹲", got.Content)
		require.Equal(t, []string{"/Health/习惯计划"}, got.SourceUrls)
		_, err = ts.Service.GetPlannerConventions(app, &v1pb.GetPlannerConventionsRequest{Domain: "diet"})
		requireCode(t, err, codes.NotFound)
	})

	t.Run("updates changed entries and deletes the ones left out", func(t *testing.T) {
		changed := thrust()
		changed.Status = "preferred"
		response, err := sync(false, changed, guideExercise(plank.Name, "Plank"))
		require.NoError(t, err)
		require.Equal(t, []string{"Plank"}, names(response.Created))
		require.Equal(t, []string{"Hip thrust"}, names(response.Updated))
		require.Equal(t, []string{"Row"}, names(response.Deleted))
		list, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{Status: "preferred"})
		require.NoError(t, err)
		require.Len(t, list.Exercises, 1)
	})

	t.Run("a dry run reports without writing", func(t *testing.T) {
		response, err := sync(true)
		require.NoError(t, err)
		require.True(t, response.DryRun)
		require.Len(t, response.Deleted, 2)
		list, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{})
		require.NoError(t, err)
		require.Len(t, list.Exercises, 2)
	})

	t.Run("one invalid entry rejects the whole request and names every problem", func(t *testing.T) {
		bad := []*v1pb.LibraryExercise{
			{Doc: theirs.Name, Name: "Theirs", Category: "strength"},
			{Doc: row.Name, Name: "Row", Category: "cardio"},
			{Doc: "memos/nope", Name: "Ghost", Category: "yoga"},
			{Doc: row.Name, Name: "Row again", Category: "strength", Status: "maybe", AgentSummary: strings.Repeat("字", 801)},
			{Name: "No doc", Category: "strength"},
			thrust(),
		}
		_, err := sync(false, bad...)
		requireCode(t, err, codes.InvalidArgument)
		for _, want := range []string{"no document of yours", "category must be", "status must be", "agent_summary has at most", "doc is required", "listed twice"} {
			require.Contains(t, err.Error(), want)
		}
		list, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{})
		require.NoError(t, err)
		require.Len(t, list.Exercises, 2, "nothing was written")
	})

	t.Run("the library is per user", func(t *testing.T) {
		list, err := ts.Service.ListExercises(ts.CreateUserContext(ctx, other.ID), &v1pb.ListExercisesRequest{})
		require.NoError(t, err)
		require.Empty(t, list.Exercises)
	})

	t.Run("an empty sync empties the library", func(t *testing.T) {
		_, err := sync(false)
		require.NoError(t, err)
		list, err := ts.Service.ListExercises(app, &v1pb.ListExercisesRequest{})
		require.NoError(t, err)
		require.Empty(t, list.Exercises)
	})
}

func guideExercise(doc, name string) *v1pb.LibraryExercise {
	return &v1pb.LibraryExercise{Doc: doc, Name: name, Category: "strength", Group: "核心"}
}

// Dropping an entry from the library only removes the entry: check-ins that link the guide keep their doc (ADR 0023).
func TestSyncPlannerLibraryKeepsWorkoutDocs(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()
	user, err := ts.CreateRegularUser(ctx, "planner")
	require.NoError(t, err)
	app := ts.CreateUserContext(ctx, user.ID)
	guide, err := ts.Service.CreateMemo(app, &v1pb.CreateMemoRequest{Memo: &v1pb.Memo{Content: "# 臀推"}})
	require.NoError(t, err)
	gym, err := ts.Service.CreateHabit(app, &v1pb.CreateHabitRequest{Habit: &v1pb.Habit{Title: "💪"}})
	require.NoError(t, err)
	useHabits(t, ts, app, "2026-10-01", gym.Name)

	_, err = ts.Service.SyncPlannerLibrary(app, &v1pb.SyncPlannerLibraryRequest{Exercises: []*v1pb.LibraryExercise{guideExercise(guide.Name, "Hip thrust")}})
	require.NoError(t, err)
	_, err = ts.Service.SetCheckIn(app, &v1pb.SetCheckInRequest{CheckIn: &v1pb.CheckIn{
		Habit: gym.Name, Date: "2026-10-22",
		Workout: &v1pb.Workout{Exercises: []*v1pb.WorkoutExercise{{Name: "Hip thrust", Doc: guide.Name}}},
	}})
	require.NoError(t, err)

	response, err := ts.Service.SyncPlannerLibrary(app, &v1pb.SyncPlannerLibraryRequest{})
	require.NoError(t, err)
	require.Len(t, response.Deleted, 1)

	checkIns, err := ts.Service.ListWorkouts(app, &v1pb.ListWorkoutsRequest{Doc: guide.Name})
	require.NoError(t, err)
	require.Len(t, checkIns.CheckIns, 1)
	require.Equal(t, guide.Name, checkIns.CheckIns[0].Workout.Exercises[0].Doc)
}
