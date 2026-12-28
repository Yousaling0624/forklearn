package uiapp

import (
	"context"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
)

type searchParams struct {
	open       bool
	query      string
	allCourses bool
	courseID   string
}

// OpenSearch opens the global Ctrl/Cmd+K search dialog.
func (a *App) OpenSearch() {
	a.SearchOpen.Set(true)
	if q := strings.TrimSpace(a.SearchQuery.Peek()); q != "" {
		a.runSearchAsync(a.ActiveCourseID.Peek(), q, a.SearchAllCourses.Peek())
	}
}

// SelectSearchHit closes the search modal, activates the matched course & node, and opens Study view.
func (a *App) SelectSearchHit(hit model.SearchHit) {
	a.SearchOpen.Set(false)
	a.ViewMode.Set(ViewModeStudy)
	if hit.CourseID == a.ActiveCourseID.Peek() {
		a.SelectNode(hit.NodeID)
		a.StatusMessage.Set(i18n.Tf("已定位节点：%s", cleanDisplayTitle(hit.Title)))
		return
	}
	a.SelectCourse(hit.CourseID, hit.NodeID)
	a.StatusMessage.Set(i18n.Tf("已切换并定位节点：%s", cleanDisplayTitle(hit.Title)))
}

func (a *App) runSearchAsync(activeCourseID, query string, allCourses bool) {
	seq := a.searchSeq.Add(1)
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		a.SearchBusy.Set(false)
		a.SearchHits.Set(nil)
		return
	}

	a.SearchBusy.Set(true)
	scopeCourseID := activeCourseID
	if allCourses {
		scopeCourseID = ""
	}
	st := a.Store()

	go func() {
		hits, err := st.SearchNodes(context.Background(), scopeCourseID, trimmed, 30)
		a.Post(func() {
			if a.searchSeq.Load() != seq {
				return
			}
			a.SearchBusy.Set(false)
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("全文检索失败：%s", err.Error()))
				return
			}
			a.SearchHits.Set(hits)
		})
	}()
}
