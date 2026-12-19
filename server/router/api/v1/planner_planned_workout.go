package v1

import (
	"context"
	"fmt"
	"strings"

	"github.com/lithammer/shortuuid/v4"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	v1pb "github.com/usememos/memos/proto/gen/api/v1"
	"github.com/usememos/memos/store"
)

// A habit todo can carry the workout planned for its day; see requirement §2.4.5 and ADR 0022.

var todoSourceFromStore = map[string]v1pb.Todo_Source{
	store.PlannerCheckInManual: v1pb.Todo_MANUAL,
	store.PlannerCheckInAgent:  v1pb.Todo_AGENT,
}

// plannerTodoSourceFor is who the caller is, as a todo or planned workout records it.
func plannerTodoSourceFor(ctx context.Context) string {
	if plannerAgent(ctx) {
		return store.PlannerCheckInAgent
	}
	return store.PlannerCheckInManual
}

// checkPlannableTodo refuses a plan on a todo that is not an active habit todo, or (given the caller's today)
// one whose day has passed: a failed habit todo is history, like a done or cancelled one.
func checkPlannableTodo(todo *store.PlannerTodo, localDate string) error {
	if todo.HabitID == 0 {
		return status.Errorf(codes.FailedPrecondition, "only a habit todo carries a planned workout")
	}
	if todo.Status != store.PlannerTodoActive {
		return status.Errorf(codes.FailedPrecondition, "the todo is closed; its planned workout no longer changes")
	}
	if localDate != "" {
		local, err := parsePlannerDate(localDate, "local_date", false)
		if err != nil {
			return err
		}
		if todo.Date < local {
			return status.Errorf(codes.FailedPrecondition, "the todo's day has passed; its planned workout no longer changes")
		}
	}
	return nil
}

// setPlannedWorkout puts a checked plan for todo, or its removal, on an update, recording the caller as its source.
func (s *APIV1Service) setPlannedWorkout(ctx context.Context, user *store.User, update *store.UpdatePlannerTodo, todo *store.PlannerTodo, workout *v1pb.Workout) error {
	planned, err := s.plannerWorkoutFromRequest(ctx, user, workout, todo.PlannedWorkout)
	if err != nil {
		return err
	}
	update.SetPlannedWorkout = true
	update.PlannedWorkout = planned
	update.PlannedWorkoutSource = ""
	if planned != nil {
		update.PlannedWorkoutSource = plannerTodoSourceFor(ctx)
	}
	return nil
}

// plannedWorkoutProblem handles an error found while checking a plan: with dry_run it is reported in the
// response, so the caller sees what would be refused; otherwise it is returned as the error it is.
func plannedWorkoutProblem(request *v1pb.SetPlannedWorkoutRequest, response *v1pb.SetPlannedWorkoutResponse, err error) (*v1pb.SetPlannedWorkoutResponse, error) {
	if code := status.Code(err); request.DryRun && (code == codes.InvalidArgument || code == codes.FailedPrecondition) {
		response.Problems = append(response.Problems, status.Convert(err).Message())
		return response, nil
	}
	return nil, err
}

// strictPlanProblems are the extra rules of a strict plan (the planner connector): every exercise links a guide
// that is in the exercise library and not marked "avoid", and a plan the user set in the app is not overwritten.
func (s *APIV1Service) strictPlanProblems(ctx context.Context, user *store.User, request *v1pb.SetPlannedWorkoutRequest, todo *store.PlannerTodo) ([]string, error) {
	problems := []string{}
	if todo != nil && todo.PlannedWorkout != nil && todo.PlannedWorkoutSource == store.PlannerCheckInManual &&
		request.Workout != nil && len(request.Workout.Exercises) > 0 {
		problems = append(problems, "the plan on this day was set by the user in the app; it is not overwritten")
	}
	if request.Workout == nil || len(request.Workout.Exercises) == 0 {
		return problems, nil
	}
	library, err := s.Store.ListPlannerLibraryExercises(ctx, user.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list the library: %v", err)
	}
	byDoc := make(map[string]*store.PlannerLibraryExercise, len(library))
	for _, e := range library {
		byDoc[e.DocUID] = e
	}
	for i, exercise := range request.Workout.Exercises {
		label := fmt.Sprintf("workout.exercises[%d] (%s)", i, exercise.Name)
		if strings.TrimSpace(exercise.Doc) == "" {
			problems = append(problems, label+": doc is required: pick the exercise from the library")
			continue
		}
		uid, err := ExtractMemoUIDFromName(strings.TrimSpace(exercise.Doc))
		if err != nil {
			problems = append(problems, label+": doc must be a document name like memos/{uid}")
			continue
		}
		entry := byDoc[uid]
		switch {
		case entry == nil:
			problems = append(problems, label+": "+exercise.Doc+" is not in the exercise library")
		case entry.Status == "avoid":
			problems = append(problems, label+": "+entry.Name+" is marked avoid in the exercise library")
		}
	}
	return problems, nil
}

func (s *APIV1Service) SetPlannedWorkout(ctx context.Context, request *v1pb.SetPlannedWorkoutRequest) (*v1pb.SetPlannedWorkoutResponse, error) {
	user, err := s.plannerUser(ctx)
	if err != nil {
		return nil, err
	}
	date, err := parsePlannerDate(request.Date, "date", false)
	if err != nil {
		return nil, err
	}
	local, err := parsePlannerDate(request.LocalDate, "local_date", false)
	if err != nil {
		return nil, err
	}
	if date < local {
		return nil, status.Errorf(codes.InvalidArgument, "a planned workout is for a date from today on")
	}
	habit, err := s.getOwnHabit(ctx, user, request.Habit)
	if err != nil {
		return nil, err
	}
	todo, err := s.habitTodoOn(ctx, user, habit.ID, date)
	if err != nil {
		return nil, err
	}

	response := &v1pb.SetPlannedWorkoutResponse{DryRun: request.DryRun}
	var kept *store.PlannerWorkout
	if todo != nil {
		if err := checkPlannableTodo(todo, local); err != nil {
			return plannedWorkoutProblem(request, response, err)
		}
		kept = todo.PlannedWorkout
		response.Previous = convertWorkoutFromStore(kept)
	}
	planned, err := s.plannerWorkoutFromRequest(ctx, user, request.Workout, kept)
	if err != nil {
		return plannedWorkoutProblem(request, response, err)
	}
	if todo == nil && planned != nil {
		if _, err := s.checkNewHabitTodo(ctx, user, request.Habit, date, local); err != nil {
			return plannedWorkoutProblem(request, response, err)
		}
	}
	if request.Strict {
		problems, err := s.strictPlanProblems(ctx, user, request, todo)
		if err != nil {
			return nil, err
		}
		if len(problems) > 0 {
			if !request.DryRun {
				return nil, status.Errorf(codes.InvalidArgument, "the plan was not set: %s", strings.Join(problems, "; "))
			}
			response.Problems = append(response.Problems, problems...)
			return response, nil
		}
	}

	switch {
	case planned == nil && (todo == nil || kept == nil):
		response.Action = "none"
	case planned == nil:
		response.Action = "clear"
	case todo == nil:
		response.Action = "create"
	case kept == nil:
		response.Action = "set"
	default:
		response.Action = "replace"
	}
	response.Planned = convertWorkoutFromStore(planned)
	if request.DryRun || response.Action == "none" && todo == nil {
		return response, nil
	}

	if todo == nil {
		// No habit todo that day: make one for the plan, as the habit button would (§2.4.5 §5).
		source := plannerTodoSourceFor(ctx)
		created, err := s.Store.CreatePlannerTodo(ctx, &store.PlannerTodo{
			UID: shortuuid.New(), CreatorID: user.ID, Title: habit.Name, Date: date, Status: store.PlannerTodoActive,
			HabitID: habit.ID, Source: source, PlannedWorkout: planned, PlannedWorkoutSource: source,
		})
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to create todo: %v", err)
		}
		response.Todo, response.Created = convertTodoFromStore(created), true
		return response, nil
	}

	update := &store.UpdatePlannerTodo{ID: todo.ID}
	if err := s.setPlannedWorkout(ctx, user, update, todo, request.Workout); err != nil {
		return nil, err
	}
	updated, err := s.Store.UpdatePlannerTodo(ctx, update)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update todo: %v", err)
	}
	response.Todo = convertTodoFromStore(updated)
	return response, nil
}
