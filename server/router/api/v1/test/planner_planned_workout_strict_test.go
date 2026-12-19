package test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	v1pb "github.com/usememos/memos/proto/gen/api/v1"
	"github.com/usememos/memos/server/auth"
)

// A dry run reports what a plan would do without writing; a strict plan (the planner connector's) only takes
// exercises of the library that are not marked avoid, and does not overwrite a plan the user set in the app.
func TestPlannedWorkoutDryRunAndStrict(t *testing.T) {
	ctx := context.Background()
	ts := NewTestService(t)
	defer ts.Cleanup()
	user, err := ts.CreateRegularUser(ctx, "planner")
	require.NoError(t, err)
	app := ts.CreateUserContext(ctx, user.ID)
	agent := auth.SetCredentialKindInContext(app, auth.CredentialKindMCP)
	const today = "2026-12-20"

	gym, err := ts.Service.CreateHabit(app, &v1pb.CreateHabitRequest{Habit: &v1pb.Habit{Title: "💪 健身"}})
	require.NoError(t, err)
	useHabits(t, ts, app, "2026-12-01", gym.Name)

	guide := func(title string) *v1pb.Memo {
		memo, err := ts.Service.CreateMemo(app, &v1pb.CreateMemoRequest{Memo: &v1pb.Memo{Content: "# " + title}})
		require.NoError(t, err)
		return memo
	}
	thrust, squat, stray := guide("臀推"), guide("深蹲"), guide("没进库")
	_, err = ts.Service.SyncPlannerLibrary(app, &v1pb.SyncPlannerLibraryRequest{Exercises: []*v1pb.LibraryExercise{
		{Doc: thrust.Name, Name: "Hip thrust", Category: "strength", Status: "selected"},
		{Doc: squat.Name, Name: "Squat", Category: "strength", Status: "avoid"},
	}})
	require.NoError(t, err)

	exercise := func(name, doc string) *v1pb.WorkoutExercise {
		return &v1pb.WorkoutExercise{Name: name, Doc: doc, Reps: []int32{12, 12}}
	}
	set := func(ctx context.Context, date string, dryRun, strict bool, exercises ...*v1pb.WorkoutExercise) (*v1pb.SetPlannedWorkoutResponse, error) {
		return ts.Service.SetPlannedWorkout(ctx, &v1pb.SetPlannedWorkoutRequest{
			Habit: gym.Name, Date: date, LocalDate: today, Workout: &v1pb.Workout{Exercises: exercises}, DryRun: dryRun, Strict: strict,
		})
	}
	planOn := func(date string) *v1pb.Workout {
		entries, err := ts.Service.ListPlannerEntries(app, &v1pb.ListPlannerEntriesRequest{StartDate: date, EndDate: date})
		require.NoError(t, err)
		for _, todo := range entries.Todos {
			if todo.Habit == gym.Name {
				return todo.PlannedWorkout
			}
		}
		return nil
	}

	t.Run("a dry run writes nothing and says what would happen", func(t *testing.T) {
		preview, err := set(agent, "2026-12-21", true, true, exercise("Hip thrust", thrust.Name))
		require.NoError(t, err)
		require.True(t, preview.DryRun)
		require.Equal(t, "create", preview.Action)
		require.Empty(t, preview.Problems)
		require.Len(t, preview.Planned.Exercises, 1)
		require.Nil(t, preview.Todo)
		require.Nil(t, planOn("2026-12-21"), "nothing was written")
	})

	t.Run("a strict plan writes once the dry run was fine, and replaces it with a preview of both sides", func(t *testing.T) {
		done, err := set(agent, "2026-12-21", false, true, exercise("Hip thrust", thrust.Name))
		require.NoError(t, err)
		require.True(t, done.Created)
		require.Equal(t, v1pb.Todo_AGENT, done.Todo.PlannedWorkoutSource)

		preview, err := set(agent, "2026-12-21", true, true, exercise("Hip thrust", thrust.Name), exercise("Hip thrust again", thrust.Name))
		require.NoError(t, err)
		require.Equal(t, "replace", preview.Action)
		require.Len(t, preview.Previous.Exercises, 1)
		require.Len(t, preview.Planned.Exercises, 2)
		require.Len(t, planOn("2026-12-21").Exercises, 1, "the preview left the plan as it was")
	})

	t.Run("strict refuses exercises outside the library, without a doc, or to avoid; a dry run lists them", func(t *testing.T) {
		bad := []*v1pb.WorkoutExercise{exercise("Squat", squat.Name), exercise("Ghost", stray.Name), {Name: "No doc"}}

		preview, err := set(agent, "2026-12-22", true, true, bad...)
		require.NoError(t, err)
		require.Len(t, preview.Problems, 3)
		require.Contains(t, preview.Problems[0], "avoid")
		require.Contains(t, preview.Problems[1], "not in the exercise library")
		require.Contains(t, preview.Problems[2], "doc is required")

		_, err = set(agent, "2026-12-22", false, true, bad...)
		requireCode(t, err, codes.InvalidArgument)
		require.Nil(t, planOn("2026-12-22"))

		// Not strict (the app's and the bot's REST path): the same plan goes in.
		_, err = set(agent, "2026-12-22", false, false, bad...)
		require.NoError(t, err)
	})

	t.Run("strict leaves a plan the user set in the app alone", func(t *testing.T) {
		made, err := set(app, "2026-12-23", false, false, exercise("Hip thrust", thrust.Name))
		require.NoError(t, err)
		require.Equal(t, v1pb.Todo_MANUAL, made.Todo.PlannedWorkoutSource)

		preview, err := set(agent, "2026-12-23", true, true, exercise("Hip thrust", thrust.Name), exercise("Hip thrust 2", thrust.Name))
		require.NoError(t, err)
		require.Len(t, preview.Problems, 1)
		require.Contains(t, preview.Problems[0], "set by the user")

		_, err = set(agent, "2026-12-23", false, true, exercise("Hip thrust", thrust.Name))
		requireCode(t, err, codes.InvalidArgument)
		require.Len(t, planOn("2026-12-23").Exercises, 1)
	})

	t.Run("a day in the past is a problem on a dry run and an error otherwise", func(t *testing.T) {
		_, err := set(agent, "2026-12-19", true, true, exercise("Hip thrust", thrust.Name))
		requireCode(t, err, codes.InvalidArgument)
	})
}
