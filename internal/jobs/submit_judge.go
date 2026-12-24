package jobs

import (
	"context"

	"github.com/syntopica/worker/internal/config"
	"github.com/syntopica/worker/internal/store"
)

const (
	minJudgeAnswers = 2
	judgeAttempts   = 2
)

func submitJudge(ctx context.Context, tx store.Conn, cfg *config.Config, group string, now float64) error {
	var id string
	_, err := queryRow(ctx, tx, "shadow_first_member", params{keyGroup: group}, &id)
	if err != nil {
		return err
	}
	first, err := loadJob(ctx, tx, id)
	if err != nil {
		return err
	}
	shadow := cfg.Queues[first.Queue].Shadow
	rows, err := queryMaps(ctx, tx, "shadow_answers", params{keyGroup: group})
	if err != nil {
		return err
	}
	member := &shadowMember{group: group, producer: producerJudge, kind: kindTask, pin: pinJudge, maxAttempts: 1}
	if len(rows) < minJudgeAnswers || shadow == nil {
		return cancelJudgeMarker(ctx, tx, first, member, now)
	}
	task, err := judgeTask(ctx, tx, group, rows)
	if err != nil {
		return err
	}
	if task == nil {
		return cancelJudgeMarker(ctx, tx, first, member, now)
	}
	member.model, member.maxAttempts = shadow.Judge, judgeAttempts
	_, err = insertShadowJob(ctx, tx, first, task, member, now)
	return err
}

// judgeTask is the judge's input, or nil when a payload it needs is lost or
// unreadable.
func judgeTask(ctx context.Context, tx store.Conn, group string, rows []map[string]any) (map[string]any, error) {
	input, err := loadJobInput(ctx, tx, text(rows[0][keyID]))
	var task map[string]any
	if err == nil && input != nil {
		task, err = judgeTaskInput(group, input, rows)
	}
	if unreadablePayload(err) {
		task, err = nil, nil
	}
	return task, err
}

func cancelJudgeMarker(ctx context.Context, tx store.Conn, job *jobRow, member *shadowMember, now float64) error {
	id, err := insertShadowJob(ctx, tx, job, map[string]any{}, member, now)
	if err != nil {
		return err
	}
	return run(ctx, tx, "cancel_judge_marker", params{keyNow: now, keyID: id})
}
