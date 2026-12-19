package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/pkg/errors"

	"github.com/usememos/memos/store"
)

const plannerExerciseColumns = "`creator_id`, `doc_uid`, `name`, `aliases`, `category`, `group_name`, `locations`, `equipment`, " +
	"`status`, `agent_summary`, `source_url`, `content_hash`, `sync_ts`"

// plannerQueryer is what both a DB and a transaction can run queries with.
type plannerQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func encodeStrings(list []string) (string, error) {
	if list == nil {
		list = []string{}
	}
	encoded, err := json.Marshal(list)
	return string(encoded), err
}

func decodeStrings(raw string) []string {
	list := []string{}
	if raw == "" {
		return list
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil || list == nil {
		return []string{}
	}
	return list
}

func queryPlannerLibraryExercises(ctx context.Context, q plannerQueryer, creatorID int32) ([]*store.PlannerLibraryExercise, error) {
	rows, err := q.QueryContext(ctx,
		"SELECT "+plannerExerciseColumns+" FROM `planner_exercise` WHERE `creator_id` = ? ORDER BY `category`, `group_name`, `name`, `doc_uid`",
		creatorID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*store.PlannerLibraryExercise{}
	for rows.Next() {
		e := &store.PlannerLibraryExercise{}
		var aliases, locations, equipment string
		if err := rows.Scan(&e.CreatorID, &e.DocUID, &e.Name, &aliases, &e.Category, &e.Group, &locations, &equipment,
			&e.Status, &e.AgentSummary, &e.SourceURL, &e.ContentHash, &e.SyncTs); err != nil {
			return nil, err
		}
		e.Aliases, e.Locations, e.Equipment = decodeStrings(aliases), decodeStrings(locations), decodeStrings(equipment)
		list = append(list, e)
	}
	return list, rows.Err()
}

func queryPlannerConventions(ctx context.Context, q plannerQueryer, creatorID int32) ([]*store.PlannerConvention, error) {
	rows, err := q.QueryContext(ctx,
		"SELECT `creator_id`, `domain`, `content`, `source_urls`, `sync_ts` FROM `planner_convention` WHERE `creator_id` = ? ORDER BY `domain`",
		creatorID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*store.PlannerConvention{}
	for rows.Next() {
		c := &store.PlannerConvention{}
		var urls string
		if err := rows.Scan(&c.CreatorID, &c.Domain, &c.Content, &urls, &c.SyncTs); err != nil {
			return nil, err
		}
		c.SourceURLs = decodeStrings(urls)
		list = append(list, c)
	}
	return list, rows.Err()
}

func (d *DB) ListPlannerLibraryExercises(ctx context.Context, creatorID int32) ([]*store.PlannerLibraryExercise, error) {
	return queryPlannerLibraryExercises(ctx, d.db, creatorID)
}

func (d *DB) ListPlannerConventions(ctx context.Context, creatorID int32) ([]*store.PlannerConvention, error) {
	return queryPlannerConventions(ctx, d.db, creatorID)
}

// sameExercise reports whether two entries are equal in everything the syncing side owns.
func sameExercise(a, b *store.PlannerLibraryExercise) bool {
	return a.Name == b.Name && a.Category == b.Category && a.Group == b.Group && a.Status == b.Status &&
		a.AgentSummary == b.AgentSummary && a.SourceURL == b.SourceURL && a.ContentHash == b.ContentHash &&
		slices.Equal(a.Aliases, b.Aliases) && slices.Equal(a.Locations, b.Locations) && slices.Equal(a.Equipment, b.Equipment)
}

func sameConvention(a, b *store.PlannerConvention) bool {
	return a.Content == b.Content && slices.Equal(a.SourceURLs, b.SourceURLs)
}

func (d *DB) SyncPlannerLibrary(
	ctx context.Context, creatorID int32, exercises []*store.PlannerLibraryExercise, conventions []*store.PlannerConvention, dryRun bool,
) (*store.PlannerLibraryDiff, error) {
	diff := &store.PlannerLibraryDiff{}
	err := d.withPlannerTx(ctx, func(tx *sql.Tx) error {
		existing, err := queryPlannerLibraryExercises(ctx, tx, creatorID)
		if err != nil {
			return errors.Wrap(err, "failed to read the library")
		}
		current := make(map[string]*store.PlannerLibraryExercise, len(existing))
		for _, e := range existing {
			current[e.DocUID] = e
		}
		wanted := make(map[string]bool, len(exercises))
		for _, e := range exercises {
			wanted[e.DocUID] = true
			old := current[e.DocUID]
			switch {
			case old == nil:
				diff.Created = append(diff.Created, e)
			case sameExercise(old, e):
				diff.Unchanged++
				continue
			default:
				diff.Updated = append(diff.Updated, e)
			}
			if dryRun {
				continue
			}
			aliases, err := encodeStrings(e.Aliases)
			if err != nil {
				return err
			}
			locations, err := encodeStrings(e.Locations)
			if err != nil {
				return err
			}
			equipment, err := encodeStrings(e.Equipment)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT OR REPLACE INTO `planner_exercise` (`creator_id`, `doc_uid`, `name`, `aliases`, `category`, `group_name`, `locations`, "+
					"`equipment`, `status`, `agent_summary`, `source_url`, `content_hash`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
				creatorID, e.DocUID, e.Name, aliases, e.Category, e.Group, locations, equipment, e.Status, e.AgentSummary, e.SourceURL, e.ContentHash,
			); err != nil {
				return errors.Wrap(err, "failed to write an exercise")
			}
		}
		for _, old := range existing {
			if wanted[old.DocUID] {
				continue
			}
			diff.Deleted = append(diff.Deleted, old)
			if dryRun {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM `planner_exercise` WHERE `creator_id` = ? AND `doc_uid` = ?", creatorID, old.DocUID); err != nil {
				return errors.Wrap(err, "failed to delete an exercise")
			}
		}

		if dryRun {
			return nil
		}
		oldConventions, err := queryPlannerConventions(ctx, tx, creatorID)
		if err != nil {
			return errors.Wrap(err, "failed to read the conventions")
		}
		currentConventions := make(map[string]*store.PlannerConvention, len(oldConventions))
		for _, c := range oldConventions {
			currentConventions[c.Domain] = c
		}
		wantedDomains := make(map[string]bool, len(conventions))
		for _, c := range conventions {
			wantedDomains[c.Domain] = true
			if old := currentConventions[c.Domain]; old != nil && sameConvention(old, c) {
				continue
			}
			urls, err := encodeStrings(c.SourceURLs)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT OR REPLACE INTO `planner_convention` (`creator_id`, `domain`, `content`, `source_urls`) VALUES (?, ?, ?, ?)",
				creatorID, c.Domain, c.Content, urls,
			); err != nil {
				return errors.Wrap(err, "failed to write a convention")
			}
		}
		for _, old := range oldConventions {
			if wantedDomains[old.Domain] {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM `planner_convention` WHERE `creator_id` = ? AND `domain` = ?", creatorID, old.Domain); err != nil {
				return errors.Wrap(err, "failed to delete a convention")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return diff, nil
}
