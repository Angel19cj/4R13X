package db

import "context"

// Plan #9: auto-sync facts between sibling tasks. Sibling tasks are peers that
// share at least one common source task (co-derived from the same parent work),
// as distinct from the source relations that selective inheritance (#12) acts
// on. Rather than copying rows between tasks, this exposes siblings' live facts
// on read, so a fact learned by one sibling is immediately visible to the
// others without a background sync job or duplicated storage.

// SiblingTaskIDs returns the ids of tasks that share at least one source task
// with the given task (excluding itself), newest first. Deleted tasks on either
// side are excluded.
func (d *DB) SiblingTaskIDs(taskID int64) ([]int64, error) {
	return d.SiblingTaskIDsContext(context.Background(), taskID)
}

func (d *DB) SiblingTaskIDsContext(ctx context.Context, taskID int64) ([]int64, error) {
	rows, err := d.QueryContext(ctx, `
SELECT DISTINCT peer.task_id
FROM task_relations mine
JOIN task_relations peer ON peer.source_task_id = mine.source_task_id AND peer.task_id <> mine.task_id
JOIN tasks pt ON pt.id = peer.task_id AND pt.deleted_at IS NULL
WHERE mine.task_id = $1
ORDER BY peer.task_id DESC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SiblingFacts returns facts drawn live from every sibling task's exploration,
// each tagged as inherited with its originating task id. limit caps the facts
// taken from each sibling. It reads current state on every call, so a sibling's
// newly recorded fact appears without any sync step.
func (d *DB) SiblingFacts(taskID int64, limit int) ([]*Node, error) {
	if limit <= 0 {
		limit = 100
	}
	siblingIDs, err := d.SiblingTaskIDs(taskID)
	if err != nil {
		return nil, err
	}
	var out []*Node
	for _, sid := range siblingIDs {
		var expID int64
		if err := d.QueryRow(`SELECT exploration_id FROM tasks WHERE id=$1 AND deleted_at IS NULL`, sid).Scan(&expID); err != nil {
			continue // raced deletion: skip
		}
		nodes, err := d.Exploration(expID).ListByKind(KindFact, limit)
		if err != nil {
			return nil, err
		}
		for _, n := range nodes {
			out = append(out, markInheritedNode(n, sid))
		}
	}
	return out, nil
}
