package v1

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1pb "github.com/usememos/memos/proto/gen/api/v1"
	"github.com/usememos/memos/store"
)

// Limits of the synced exercise library (requirement planner-agent-connector §2.2, §2.3).
const (
	plannerLibraryMaxExercises    = 500
	plannerLibraryMaxName         = 100
	plannerLibraryMaxListItems    = 10
	plannerLibraryMaxItemLength   = 100
	plannerLibraryMaxGroup        = 30
	plannerLibraryMaxSummary      = 800
	plannerLibraryMaxURL          = 500
	plannerLibraryMaxHash         = 100
	plannerLibraryMaxConvention   = 4096
	plannerLibraryMaxSourceURLs   = 20
	plannerLibraryMaxProblems     = 20
	plannerLibraryDefaultPageSize = 100
	plannerLibraryBatchLimit      = 20
	plannerConventionWorkout      = "workout"
)

var (
	plannerLibraryCategories = []string{"strength", "stretch", "yoga"}
	plannerLibraryLocations  = []string{"gym", "bedroom"}
	plannerLibraryStatuses   = []string{"selected", "preferred", "candidate", "avoid"}
	plannerConventionDomains = []string{plannerConventionWorkout}
)

// problems collects what is wrong with a request, so a rejected sync lists all of it at once.
type problems []string

func (p *problems) add(format string, args ...any) {
	*p = append(*p, fmt.Sprintf(format, args...))
}

func (p problems) err() error {
	if len(p) == 0 {
		return nil
	}
	shown := p
	more := ""
	if len(shown) > plannerLibraryMaxProblems {
		more = fmt.Sprintf(" (and %d more)", len(shown)-plannerLibraryMaxProblems)
		shown = shown[:plannerLibraryMaxProblems]
	}
	return status.Errorf(codes.InvalidArgument, "the library was not synced: %s%s", strings.Join(shown, "; "), more)
}

// checkStringList trims a list of short strings, dropping empty ones.
func checkStringList(list []string, field string, maxItems, maxLength int, p *problems) []string {
	result := make([]string, 0, len(list))
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if utf8.RuneCountInString(item) > maxLength {
			p.add("%s has an item over %d characters", field, maxLength)
			continue
		}
		if !slices.Contains(result, item) {
			result = append(result, item)
		}
	}
	if len(result) > maxItems {
		p.add("%s has at most %d items", field, maxItems)
	}
	return result
}

func (s *APIV1Service) SyncPlannerLibrary(ctx context.Context, request *v1pb.SyncPlannerLibraryRequest) (*v1pb.SyncPlannerLibraryResponse, error) {
	user, err := s.plannerUser(ctx)
	if err != nil {
		return nil, err
	}
	if len(request.Exercises) > plannerLibraryMaxExercises {
		return nil, status.Errorf(codes.InvalidArgument, "the library has at most %d exercises", plannerLibraryMaxExercises)
	}
	var p problems
	exercises := make([]*store.PlannerLibraryExercise, 0, len(request.Exercises))
	seen := map[string]bool{}
	known := map[string]bool{}
	for i, item := range request.Exercises {
		label := fmt.Sprintf("exercises[%d]", i)
		if item == nil {
			p.add("%s is empty", label)
			continue
		}
		e := &store.PlannerLibraryExercise{
			CreatorID:    user.ID,
			Name:         strings.TrimSpace(item.Name),
			Category:     strings.TrimSpace(item.Category),
			Group:        strings.TrimSpace(item.Group),
			Status:       strings.TrimSpace(item.Status),
			AgentSummary: strings.TrimSpace(item.AgentSummary),
			SourceURL:    strings.TrimSpace(item.SourceUrl),
			ContentHash:  strings.TrimSpace(item.ContentHash),
		}
		if e.Name != "" {
			label = fmt.Sprintf("exercises[%d] (%s)", i, e.Name)
		}
		if strings.TrimSpace(item.Doc) == "" {
			p.add("%s: doc is required", label)
		} else if uid, err := s.checkExerciseDoc(ctx, user, item.Doc, label+".doc", known); err != nil {
			if status.Code(err) == codes.Internal {
				return nil, err
			}
			p.add("%s", status.Convert(err).Message())
		} else if seen[uid] {
			p.add("%s: %s is listed twice", label, item.Doc)
		} else {
			seen[uid] = true
			e.DocUID = uid
		}
		if e.Name == "" || utf8.RuneCountInString(e.Name) > plannerLibraryMaxName {
			p.add("%s: name is required, at most %d characters", label, plannerLibraryMaxName)
		}
		if !slices.Contains(plannerLibraryCategories, e.Category) {
			p.add("%s: category must be one of %s", label, strings.Join(plannerLibraryCategories, ", "))
		}
		if utf8.RuneCountInString(e.Group) > plannerLibraryMaxGroup {
			p.add("%s: group has at most %d characters", label, plannerLibraryMaxGroup)
		}
		if e.Status == "" {
			e.Status = "candidate"
		}
		if !slices.Contains(plannerLibraryStatuses, e.Status) {
			p.add("%s: status must be one of %s", label, strings.Join(plannerLibraryStatuses, ", "))
		}
		if utf8.RuneCountInString(e.AgentSummary) > plannerLibraryMaxSummary {
			p.add("%s: agent_summary has at most %d characters", label, plannerLibraryMaxSummary)
		}
		if utf8.RuneCountInString(e.SourceURL) > plannerLibraryMaxURL {
			p.add("%s: source_url has at most %d characters", label, plannerLibraryMaxURL)
		}
		if utf8.RuneCountInString(e.ContentHash) > plannerLibraryMaxHash {
			p.add("%s: content_hash has at most %d characters", label, plannerLibraryMaxHash)
		}
		e.Aliases = checkStringList(item.Aliases, label+".aliases", plannerLibraryMaxListItems, plannerLibraryMaxItemLength, &p)
		e.Equipment = checkStringList(item.Equipment, label+".equipment", plannerLibraryMaxListItems, plannerLibraryMaxItemLength, &p)
		e.Locations = checkStringList(item.Locations, label+".locations", len(plannerLibraryLocations), plannerLibraryMaxItemLength, &p)
		for _, location := range e.Locations {
			if !slices.Contains(plannerLibraryLocations, location) {
				p.add("%s: locations must be among %s", label, strings.Join(plannerLibraryLocations, ", "))
				break
			}
		}
		exercises = append(exercises, e)
	}

	conventions := make([]*store.PlannerConvention, 0, len(request.Conventions))
	domains := map[string]bool{}
	for i, item := range request.Conventions {
		label := fmt.Sprintf("conventions[%d]", i)
		if item == nil {
			p.add("%s is empty", label)
			continue
		}
		c := &store.PlannerConvention{CreatorID: user.ID, Domain: strings.TrimSpace(item.Domain), Content: strings.TrimSpace(item.Content)}
		if !slices.Contains(plannerConventionDomains, c.Domain) {
			p.add("%s: domain must be one of %s", label, strings.Join(plannerConventionDomains, ", "))
		} else if domains[c.Domain] {
			p.add("%s: domain %s is listed twice", label, c.Domain)
		}
		domains[c.Domain] = true
		if c.Content == "" || len(c.Content) > plannerLibraryMaxConvention {
			p.add("%s: content is required, at most %d bytes", label, plannerLibraryMaxConvention)
		}
		c.SourceURLs = checkStringList(item.SourceUrls, label+".source_urls", plannerLibraryMaxSourceURLs, plannerLibraryMaxURL, &p)
		conventions = append(conventions, c)
	}
	if err := p.err(); err != nil {
		return nil, err
	}

	diff, err := s.Store.SyncPlannerLibrary(ctx, user.ID, exercises, conventions, request.DryRun)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sync the library: %v", err)
	}
	return &v1pb.SyncPlannerLibraryResponse{
		Created:   libraryRefs(diff.Created),
		Updated:   libraryRefs(diff.Updated),
		Deleted:   libraryRefs(diff.Deleted),
		Unchanged: diff.Unchanged,
		DryRun:    request.DryRun,
	}, nil
}

func libraryRefs(list []*store.PlannerLibraryExercise) []*v1pb.LibraryExerciseRef {
	refs := make([]*v1pb.LibraryExerciseRef, 0, len(list))
	for _, e := range list {
		refs = append(refs, &v1pb.LibraryExerciseRef{Doc: MemoNamePrefix + e.DocUID, Name: e.Name})
	}
	return refs
}

func convertLibraryExercise(e *store.PlannerLibraryExercise, withSummary bool) *v1pb.LibraryExercise {
	result := &v1pb.LibraryExercise{
		Doc:         MemoNamePrefix + e.DocUID,
		Name:        e.Name,
		Aliases:     e.Aliases,
		Category:    e.Category,
		Group:       e.Group,
		Locations:   e.Locations,
		Equipment:   e.Equipment,
		Status:      e.Status,
		SourceUrl:   e.SourceURL,
		ContentHash: e.ContentHash,
		SyncTime:    timestamppb.New(time.Unix(e.SyncTs, 0)),
	}
	if withSummary {
		result.AgentSummary = e.AgentSummary
	}
	return result
}

func (s *APIV1Service) ListExercises(ctx context.Context, request *v1pb.ListExercisesRequest) (*v1pb.ListExercisesResponse, error) {
	user, err := s.plannerUser(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.Store.ListPlannerLibraryExercises(ctx, user.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list the library: %v", err)
	}
	conventions, err := s.Store.ListPlannerConventions(ctx, user.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list the conventions: %v", err)
	}
	var lastSync int64
	for _, e := range all {
		lastSync = max(lastSync, e.SyncTs)
	}
	for _, c := range conventions {
		lastSync = max(lastSync, c.SyncTs)
	}

	offset := 0
	if request.PageToken != "" {
		if offset, err = strconv.Atoi(request.PageToken); err != nil || offset < 0 {
			return nil, status.Errorf(codes.InvalidArgument, "page_token is not one this server gave")
		}
	}
	pageSize := int(request.PageSize)
	if pageSize <= 0 || pageSize > plannerLibraryDefaultPageSize {
		pageSize = plannerLibraryDefaultPageSize
	}

	response := &v1pb.ListExercisesResponse{Exercises: []*v1pb.LibraryExercise{}}
	if lastSync > 0 {
		response.LastSyncTime = timestamppb.New(time.Unix(lastSync, 0))
	}
	matched := 0
	for _, e := range all {
		if request.Category != "" && e.Category != request.Category ||
			request.Group != "" && e.Group != request.Group ||
			request.Status != "" && e.Status != request.Status ||
			request.Location != "" && !slices.Contains(e.Locations, request.Location) {
			continue
		}
		matched++
		if matched <= offset {
			continue
		}
		if len(response.Exercises) == pageSize {
			response.NextPageToken = strconv.Itoa(offset + pageSize)
			break
		}
		response.Exercises = append(response.Exercises, convertLibraryExercise(e, request.IncludeSummary))
	}
	return response, nil
}

func (s *APIV1Service) BatchGetExercises(ctx context.Context, request *v1pb.BatchGetExercisesRequest) (*v1pb.BatchGetExercisesResponse, error) {
	user, err := s.plannerUser(ctx)
	if err != nil {
		return nil, err
	}
	if len(request.Docs) == 0 || len(request.Docs) > plannerLibraryBatchLimit {
		return nil, status.Errorf(codes.InvalidArgument, "docs takes 1 to %d documents", plannerLibraryBatchLimit)
	}
	all, err := s.Store.ListPlannerLibraryExercises(ctx, user.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list the library: %v", err)
	}
	byDoc := make(map[string]*store.PlannerLibraryExercise, len(all))
	for _, e := range all {
		byDoc[e.DocUID] = e
	}
	response := &v1pb.BatchGetExercisesResponse{Exercises: []*v1pb.LibraryExercise{}}
	for _, name := range request.Docs {
		uid, err := ExtractMemoUIDFromName(strings.TrimSpace(name))
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "docs must be document names like memos/{uid}, got %q", name)
		}
		if e := byDoc[uid]; e != nil {
			response.Exercises = append(response.Exercises, convertLibraryExercise(e, true))
		}
	}
	return response, nil
}

func (s *APIV1Service) GetPlannerConventions(ctx context.Context, request *v1pb.GetPlannerConventionsRequest) (*v1pb.PlannerConventions, error) {
	user, err := s.plannerUser(ctx)
	if err != nil {
		return nil, err
	}
	conventions, err := s.Store.ListPlannerConventions(ctx, user.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list the conventions: %v", err)
	}
	for _, c := range conventions {
		if c.Domain == strings.TrimSpace(request.Domain) {
			return &v1pb.PlannerConventions{
				Domain: c.Domain, Content: c.Content, SourceUrls: c.SourceURLs, SyncTime: timestamppb.New(time.Unix(c.SyncTs, 0)),
			}, nil
		}
	}
	return nil, status.Errorf(codes.NotFound, "no conventions synced for %q", request.Domain)
}
