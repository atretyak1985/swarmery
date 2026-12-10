package api

import (
	"net/http"
	"sort"
	"strconv"
)

// Review handovers by cause (review_handovers, migration 0145): every time a
// phase's review cycle ends in an operator decision, phaserun.handOverReview
// records why — spec (every finding of the FAIL blames the phase doc), executor
// (the FAIL still stands after the automatic rounds) or incomplete (D20) — and,
// since migration 0148, test-writer: the strict test-writer stage failed before
// the executor started (phaserun/testwriter.go). The
// counts say whether phases reach the operator because of their docs or because
// of their executors, and let a later wave sample a reviewer that overuses spec.
//
//	GET /api/reviews/handovers[?project=<slug|name|id>][&taskId=N]

// handoverCauseKeys is the cause vocabulary, every key always present in a count.
var handoverCauseKeys = []string{"spec", "executor", "incomplete", "test-writer"}

// causeCounts is one handoversByCause object: cause → count, every cause
// present even at zero.
type causeCounts map[string]int

func newCauseCounts() causeCounts {
	c := causeCounts{}
	for _, k := range handoverCauseKeys {
		c[k] = 0
	}
	return c
}

type handoverProjectDTO struct {
	ProjectSlug      string      `json:"projectSlug"`
	HandoversByCause causeCounts `json:"handoversByCause"`
}

type handoverPlanDTO struct {
	TaskID           int64       `json:"taskId"`
	PlanTitle        string      `json:"planTitle"`
	ProjectSlug      string      `json:"projectSlug"`
	HandoversByCause causeCounts `json:"handoversByCause"`
}

// handoversDTO is the response: the overall counts, then per project and per
// plan (both sorted, never null).
type handoversDTO struct {
	HandoversByCause causeCounts          `json:"handoversByCause"`
	ByProject        []handoverProjectDTO `json:"byProject"`
	ByPlan           []handoverPlanDTO    `json:"byPlan"`
}

// reviewHandovers — GET /api/reviews/handovers. 200 handoversDTO, narrowed by
// the shared ?project= scope and/or ?taskId=; 400 on a bad taskId.
func (h *Handler) reviewHandovers(w http.ResponseWriter, r *http.Request) {
	query := `
		SELECT hv.workspace_task_id, COALESCE(t.title, ''), COALESCE(p.slug, ''), hv.cause, COUNT(*)
		  FROM review_handovers hv
		  LEFT JOIN tasks t ON t.id = hv.workspace_task_id
		  LEFT JOIN projects p ON p.id = t.project_id
		 WHERE 1 = 1`
	var args []any
	if v := r.URL.Query().Get("taskId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeClientErr(w, http.StatusBadRequest, "invalid taskId")
			return
		}
		query += " AND hv.workspace_task_id = ?"
		args = append(args, id)
	}
	if pred, pargs := scopeFilter(r); pred != "" {
		query += pred
		args = append(args, pargs...)
	}
	query += " GROUP BY hv.workspace_task_id, hv.cause"

	rows, err := h.rdb().Query(query, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()
	out := handoversDTO{
		HandoversByCause: newCauseCounts(),
		ByProject:        []handoverProjectDTO{},
		ByPlan:           []handoverPlanDTO{},
	}
	plans := map[int64]*handoverPlanDTO{}
	projects := map[string]causeCounts{}
	for rows.Next() {
		var (
			taskID      int64
			title, slug string
			cause       string
			n           int
		)
		if err := rows.Scan(&taskID, &title, &slug, &cause, &n); err != nil {
			writeErr(w, err)
			return
		}
		out.HandoversByCause[cause] += n
		p, ok := plans[taskID]
		if !ok {
			p = &handoverPlanDTO{TaskID: taskID, PlanTitle: title, ProjectSlug: slug, HandoversByCause: newCauseCounts()}
			plans[taskID] = p
		}
		p.HandoversByCause[cause] += n
		if projects[slug] == nil {
			projects[slug] = newCauseCounts()
		}
		projects[slug][cause] += n
	}
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}
	for _, p := range plans {
		out.ByPlan = append(out.ByPlan, *p)
	}
	sort.Slice(out.ByPlan, func(i, j int) bool { return out.ByPlan[i].TaskID < out.ByPlan[j].TaskID })
	for slug, c := range projects {
		out.ByProject = append(out.ByProject, handoverProjectDTO{ProjectSlug: slug, HandoversByCause: c})
	}
	sort.Slice(out.ByProject, func(i, j int) bool { return out.ByProject[i].ProjectSlug < out.ByProject[j].ProjectSlug })
	writeJSON(w, out, nil)
}
