package db

import (
	"database/sql"
	"errors"
	"fmt"
)

// Plan #11: findings chaining. A finding can declare a dependency on another
// finding — "this is only reachable/exploitable because that prerequisite
// holds" — recording an attack chain in the exploration graph via a depends_on
// edge (src=dependent, dst=prerequisite). Both endpoints must be finding nodes
// in this exploration.

// ErrNotFinding is returned when a chain endpoint is not a confirmed finding node.
var ErrNotFinding = errors.New("finding chain: endpoint is not a finding node")

// ErrChainCycle is returned when linking would create a direct dependency cycle
// (a already depends on b and the call asks b to depend on a).
var ErrChainCycle = errors.New("finding chain: would create a dependency cycle")

// requireFinding loads a node and verifies it is a finding in this exploration.
func (s *ExplorationStore) requireFinding(id int64) error {
	n, err := s.GetNode(id)
	if err != nil {
		return err
	}
	if n == nil {
		return fmt.Errorf("finding chain: node %d not found in this task", id)
	}
	if n.Kind != KindFinding {
		return fmt.Errorf("%w: node %d is a %q", ErrNotFinding, id, n.Kind)
	}
	return nil
}

// LinkFindingDependency records that the `dependent` finding builds on the
// `prerequisite` finding. Both must be finding nodes in this exploration. It
// refuses a self-link and a direct reverse edge (which would be a 2-cycle). The
// underlying edge insert is idempotent (ON CONFLICT DO NOTHING).
func (s *ExplorationStore) LinkFindingDependency(dependent, prerequisite int64) error {
	if dependent == prerequisite {
		return fmt.Errorf("%w: a finding cannot depend on itself", ErrChainCycle)
	}
	if err := s.requireFinding(dependent); err != nil {
		return err
	}
	if err := s.requireFinding(prerequisite); err != nil {
		return err
	}
	// Reject the trivial reverse edge: prerequisite already depends on dependent.
	var reverse int
	if err := s.db.QueryRow(`SELECT 1 FROM exploration_edges
WHERE exploration_id=$1 AND src_id=$2 AND rel=$3 AND dst_id=$4`,
		s.expID, prerequisite, RelDependsOn, dependent).Scan(&reverse); err == nil {
		return ErrChainCycle
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return s.Link(dependent, RelDependsOn, prerequisite)
}

// FindingPrerequisites returns the ids of findings this finding depends on
// (dependent --depends_on--> prerequisite), oldest edge first.
func (s *ExplorationStore) FindingPrerequisites(findingID int64) ([]int64, error) {
	return s.chainNeighbors(`src_id`, `dst_id`, findingID)
}

// FindingDependents returns the ids of findings that depend on this finding
// (dependent --depends_on--> this).
func (s *ExplorationStore) FindingDependents(findingID int64) ([]int64, error) {
	return s.chainNeighbors(`dst_id`, `src_id`, findingID)
}

// chainNeighbors walks one direction of the depends_on relation: match `matchCol`
// against findingID and return `selCol`.
func (s *ExplorationStore) chainNeighbors(matchCol, selCol string, findingID int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT `+selCol+` FROM exploration_edges
WHERE exploration_id=$1 AND `+matchCol+`=$2 AND rel=$3
ORDER BY created_at`, s.expID, findingID, RelDependsOn)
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
