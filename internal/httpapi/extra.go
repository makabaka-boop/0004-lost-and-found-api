package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/service"
)

// listNotifications handles GET /api/v1/notifications.
func (a *api) listNotifications(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	onlyUnread := q.Get("unread") == "true"

	items, total, err := a.svc.ListNotifications(r.Context(), id.ID, onlyUnread, page, pageSize)
	if err != nil {
		writeErr(w, err)
		return
	}
	resp := map[string]any{"notifications": items, "total": total}
	writeData(w, http.StatusOK, resp)
}

// markNotificationRead handles POST /api/v1/notifications/{id}/read.
func (a *api) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	notifID, idErr := pathID(r)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	if err := a.svc.MarkNotificationRead(r.Context(), id.ID, notifID); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listAttachments handles GET /api/v1/items/{id}/attachments.
func (a *api) listAttachments(w http.ResponseWriter, r *http.Request) {
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	atts, err := a.svc.ListAttachments(r.Context(), itemID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"attachments": atts})
}

// addAttachment handles POST /api/v1/items/{id}/attachments (multipart upload).
func (a *api) addAttachment(w http.ResponseWriter, r *http.Request) {
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, errs.Validation("上传解析失败", nil))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, errs.Validation("缺少 file 字段", nil))
		return
	}
	defer file.Close()

	att, err := a.svc.AddAttachment(r.Context(), a.storage, service.AttachmentInput{
		ItemID:    itemID,
		ObjectKey: header.Filename,
		MimeType:  header.Header.Get("Content-Type"),
		Reader:    file,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusCreated, att)
}

// deleteAttachment handles DELETE /api/v1/items/{id}/attachments/{aid}.
func (a *api) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	itemID, idErr := pathIDAt(r, 3)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	aid, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	if err := a.svc.DeleteAttachment(r.Context(), a.storage, itemID, aid); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelClaim handles POST /api/v1/claims/{id}/cancel.
func (a *api) cancelClaim(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	claimID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	claim, err := a.svc.CancelClaim(r.Context(), claimID, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, claim)
}

// addClaimMaterial handles POST /api/v1/claims/{id}/materials.
func (a *api) addClaimMaterial(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	claimID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	var body struct {
		Content   string `json:"content"`
		ObjectKey string `json:"object_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}
	m, err := a.svc.AddClaimMaterial(r.Context(), service.AddMaterialInput{
		ClaimID:   claimID,
		Applicant: id,
		Content:   body.Content,
		ObjectKey: body.ObjectKey,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusCreated, m)
}

// listClaimMaterials handles GET /api/v1/claims/{id}/materials.
func (a *api) listClaimMaterials(w http.ResponseWriter, r *http.Request) {
	claimID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	materials, err := a.svc.ListClaimMaterials(r.Context(), claimID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"materials": materials})
}

// itemStats handles GET /api/v1/stats/items.
func (a *api) itemStats(w http.ResponseWriter, r *http.Request) {
	if _, e := requireIdentity(r.Context()); e != nil {
		writeError(w, e)
		return
	}
	q := r.URL.Query()
	stats, err := a.svc.ItemStatistics(r.Context(), service.StatsInput{
		TimeFrom: q.Get("time_from"),
		TimeTo:   q.Get("time_to"),
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, stats)
}

// itemMatches handles GET /api/v1/items/{id}/matches.
func (a *api) itemMatches(w http.ResponseWriter, r *http.Request) {
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	matches, err := a.svc.SuggestMatches(r.Context(), service.MatchInput{ItemID: itemID, Limit: limit})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"matches": matches})
}

// queryLogs handles GET /api/v1/logs (global log search, admin).
func (a *api) queryLogs(w http.ResponseWriter, r *http.Request) {
	if _, e := requireIdentity(r.Context()); e != nil {
		writeError(w, e)
		return
	}
	q := r.URL.Query()
	in := service.QueryLogsInput{
		ItemID:     int64(atoiDefault(q.Get("item_id"), 0)),
		FromStatus: model.ItemStatus(q.Get("from_status")),
		ToStatus:   model.ItemStatus(q.Get("to_status")),
		Result:     model.LogResult(q.Get("result")),
		OperatorID: int64(atoiDefault(q.Get("operator_id"), 0)),
		Page:       atoiDefault(q.Get("page"), 1),
		PageSize:   atoiDefault(q.Get("page_size"), 20),
	}
	if v := q.Get("time_from"); v != "" {
		in.TimeFrom = &v
	}
	if v := q.Get("time_to"); v != "" {
		in.TimeTo = &v
	}
	logs, total, err := a.svc.QueryLogs(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"logs": logs, "total": total})
}

// exportLogs handles GET /api/v1/logs/export (CSV download, admin).
func (a *api) exportLogs(w http.ResponseWriter, r *http.Request) {
	if _, e := requireIdentity(r.Context()); e != nil {
		writeError(w, e)
		return
	}
	q := r.URL.Query()
	in := service.QueryLogsInput{
		ItemID:     int64(atoiDefault(q.Get("item_id"), 0)),
		FromStatus: model.ItemStatus(q.Get("from_status")),
		ToStatus:   model.ItemStatus(q.Get("to_status")),
		Result:     model.LogResult(q.Get("result")),
		OperatorID: int64(atoiDefault(q.Get("operator_id"), 0)),
	}
	if v := q.Get("time_from"); v != "" {
		in.TimeFrom = &v
	}
	if v := q.Get("time_to"); v != "" {
		in.TimeTo = &v
	}
	csvBytes, err := a.svc.ExportLogsCSV(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=status_change_logs.csv")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(csvBytes)
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
