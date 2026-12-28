package data

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type usageRecord struct {
	TurnID              string `gorm:"primaryKey"`
	ProjectID           string
	ChatThreadID        string
	UserID              *string
	AuthProfileID       *string
	Model               string
	Status              biz.ChatTurnStatus
	Reported            bool
	InputTokens         int64
	OutputTokens        int64
	CacheCreationTokens int64
	CacheReadTokens     int64
	ModelCalls          int64
	CostUSD             *float64 `gorm:"column:cost_usd"`
	DurationMS          int64    `gorm:"column:duration_ms"`
	ModelDurationMS     int64    `gorm:"column:model_duration_ms"`
	EndedAt             time.Time
}

// recordUsage stores what a turn consumed. When another worker ended the turn
// already, because this one seemed dead, the record with a report wins.
func recordUsage(tx *gorm.DB, turn biz.ChatTurn, end biz.ChatTurnEnd) error {
	u := end.Usage
	row := usageRecord{TurnID: turn.ID, ProjectID: turn.ProjectID, ChatThreadID: turn.ThreadID, UserID: optional(turn.User.ID),
		AuthProfileID: optional(turn.AuthProfileID), Model: turn.Model, Status: end.Status, Reported: u.Reported(),
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheCreationTokens: u.CacheCreationTokens, CacheReadTokens: u.CacheReadTokens,
		ModelCalls: u.ModelCalls, DurationMS: u.Duration.Milliseconds(), ModelDurationMS: u.ModelDuration.Milliseconds(), EndedAt: end.At}
	if u.CostKnown {
		row.CostUSD = &u.CostUSD
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "turn_id"}},
		Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "excluded.reported AND NOT usage_records.reported"}}},
		DoUpdates: clause.AssignmentColumns([]string{"reported", "input_tokens", "output_tokens", "cache_creation_tokens", "cache_read_tokens",
			"model_calls", "cost_usd", "duration_ms", "model_duration_ms"})}).Create(&row).Error
}

// usageSums are the columns of usageTotals over a set of usage records.
const usageSums = `count(*) AS turns, count(*) FILTER (WHERE NOT reported) AS unreported,
	COALESCE(sum(input_tokens), 0)::bigint AS input_tokens, COALESCE(sum(output_tokens), 0)::bigint AS output_tokens,
	COALESCE(sum(cache_creation_tokens), 0)::bigint AS cache_creation_tokens, COALESCE(sum(cache_read_tokens), 0)::bigint AS cache_read_tokens,
	COALESCE(sum(model_calls), 0)::bigint AS model_calls, sum(cost_usd) AS cost_usd, count(*) FILTER (WHERE cost_usd IS NULL) AS unknown_cost,
	COALESCE(sum(duration_ms), 0)::bigint AS duration_ms, COALESCE(sum(model_duration_ms), 0)::bigint AS model_duration_ms`

type usageTotals struct {
	Turns, Unreported                    int64
	InputTokens, OutputTokens            int64
	CacheCreationTokens, CacheReadTokens int64
	ModelCalls                           int64
	CostUSD                              *float64 `gorm:"column:cost_usd"`
	UnknownCost                          int64
	DurationMS                           int64 `gorm:"column:duration_ms"`
	ModelDurationMS                      int64 `gorm:"column:model_duration_ms"`
}

func (t usageTotals) entity() biz.UsageTotals {
	return biz.UsageTotals{Turns: t.Turns, Unreported: t.Unreported, InputTokens: t.InputTokens, OutputTokens: t.OutputTokens,
		CacheCreationTokens: t.CacheCreationTokens, CacheReadTokens: t.CacheReadTokens, ModelCalls: t.ModelCalls,
		CostUSD: t.CostUSD, UnknownCost: t.UnknownCost,
		Duration: time.Duration(t.DurationMS) * time.Millisecond, ModelDuration: time.Duration(t.ModelDurationMS) * time.Millisecond}
}

type usageGroup struct {
	ID        *string
	ProjectID *string
	Totals    usageTotals `gorm:"embedded"`
}

// usageSource says how a grouping adds up usage records: by which columns, with
// which of them as the ID, and which table and column have the names.
type usageSource struct{ groupBy, id, projectID, table, name string }

var usageSources = map[biz.UsageGrouping]usageSource{
	biz.UsageByProject: {"project_id", "project_id", "NULL", "projects", "name"},
	biz.UsageByUser:    {"user_id", "user_id", "NULL", "users", "name"},
	// own_thread_id is NULL for the threads that the report must not tell apart.
	biz.UsageByChatThread: {"own_thread_id, project_id", "own_thread_id", "project_id", "chat_threads", "title"},
}

// Usage implements biz.UsageRepo.
func (s *Store) Usage(ctx context.Context, by biz.UsageGrouping, filter biz.UsageFilter, offset, limit int) (biz.UsageReport, error) {
	source, ok := usageSources[by]
	if !ok {
		return biz.UsageReport{}, fmt.Errorf("unknown usage grouping %q", by)
	}
	var report biz.UsageReport
	// One snapshot, so that the groups add up to the totals.
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var totals struct {
			Totals usageTotals `gorm:"embedded"`
			Groups int
		}
		// ROW makes NULL count as a group too.
		if err := usageRecords(tx, filter).Select(usageSums + ", count(DISTINCT ROW(" + source.groupBy + ")) AS groups").Scan(&totals).Error; err != nil {
			return err
		}
		report.Totals, report.Count = totals.Totals.entity(), totals.Groups
		var rows []usageGroup
		if err := usageRecords(tx, filter).Select(source.id + " AS id, " + source.projectID + " AS project_id, " + usageSums).Group(source.groupBy).
			Order("sum(input_tokens + output_tokens + cache_creation_tokens + cache_read_tokens) DESC, count(*) DESC, " + source.groupBy).
			Offset(offset).Limit(limit).Scan(&rows).Error; err != nil {
			return err
		}
		report.Groups = make([]biz.UsageGroup, len(rows))
		for i, row := range rows {
			report.Groups[i] = biz.UsageGroup{ID: value(row.ID), Deleted: true, ProjectID: value(row.ProjectID), UsageTotals: row.Totals.entity()}
			if by == biz.UsageByChatThread {
				report.Groups[i].Deleted = false // Deleted threads are among the others.
			}
		}
		return nameUsageGroups(tx, source, report.Groups)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return report, err
}

// ownUsageThreads selects the IDs of the Chat Threads that a report may tell
// apart: see biz.UsageFilter.ThreadsOf.
func ownUsageThreads(tx *gorm.DB, userID string) *gorm.DB {
	if userID == "" {
		return tx.Raw("SELECT NULL::uuid WHERE false")
	}
	return tx.Raw("SELECT id FROM chat_threads WHERE created_by = ? AND project_id IN (?)", userID, sharedProjects(tx, userID))
}

// usageRecords selects the records of a report, with the additional column
// own_thread_id.
func usageRecords(tx *gorm.DB, filter biz.UsageFilter) *gorm.DB {
	records := tx.Model(&usageRecord{}).
		Select("*, CASE WHEN chat_thread_id IN (?) THEN chat_thread_id END AS own_thread_id", ownUsageThreads(tx, filter.ThreadsOf))
	q := tx.Table("(?) AS usage_records", records)
	if filter.From != nil {
		q = q.Where("ended_at >= ?", *filter.From)
	}
	if filter.To != nil {
		q = q.Where("ended_at < ?", *filter.To)
	}
	for column, ids := range map[string][]string{"project_id": filter.ProjectIDs, "user_id": filter.UserIDs, "own_thread_id": filter.ChatThreadIDs} {
		if len(ids) > 0 {
			q = q.Where(clause.IN{Column: clause.Column{Name: column}, Values: anySlice(ids)})
		}
	}
	if filter.SharedWith != "" {
		q = q.Where("project_id IN (?)", sharedProjects(tx, filter.SharedWith))
	}
	return q
}

func anySlice(ids []string) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// nameUsageGroups completes the groups whose record still exists.
func nameUsageGroups(tx *gorm.DB, source usageSource, groups []biz.UsageGroup) error {
	ids := make([]string, 0, len(groups))
	index := make(map[string]int, len(groups))
	for i, group := range groups {
		if group.ID != "" {
			ids, index[group.ID] = append(ids, group.ID), i
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var names []struct{ ID, Name string }
	if err := tx.Table(source.table).Select("id, "+source.name+" AS name").Where("id IN ?", ids).Scan(&names).Error; err != nil {
		return err
	}
	for _, named := range names {
		group := &groups[index[named.ID]]
		group.Name, group.Deleted = named.Name, false
	}
	return nil
}
