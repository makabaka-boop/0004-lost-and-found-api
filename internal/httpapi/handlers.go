package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/repository"
	"lostfound/internal/service"
	"lostfound/internal/storage"
)

// Pinger reports whether the database is reachable.
type Pinger interface {
	Ping(ctx context.Context) bool
}

// api holds references to the service layer and health probe.
type api struct {
	svc     *service.Service
	pinger  Pinger
	storage storage.Store
}

func newAPI(svc *service.Service, pinger Pinger, st storage.Store) *api {
	return &api{svc: svc, pinger: pinger, storage: st}
}

// healthz reports service and database health.
func (a *api) healthz(w http.ResponseWriter, r *http.Request) {
	if a.pinger.Ping(r.Context()) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "up"})
		return
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "db": "down"})
}

// createItem handles POST /api/v1/items.
func (a *api) createItem(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}

	var body struct {
		Type        model.ItemType `json:"type"`
		Title       string         `json:"title"`
		Description string         `json:"description"`
		Category    string         `json:"category"`
		Location    string         `json:"location"`
		EventTime   time.Time      `json:"event_time"`
		Contact     string         `json:"contact"`
		ImageURL    *string        `json:"image_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}

	item, err := a.svc.CreateItem(r.Context(), service.CreateItemInput{
		Type:        body.Type,
		Title:       body.Title,
		Description: body.Description,
		Category:    body.Category,
		Location:    body.Location,
		EventTime:   body.EventTime,
		Contact:     body.Contact,
		ImageURL:    body.ImageURL,
		PublisherID: id.ID,
		Role:        id.Role,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusCreated, item)
}

// listItems handles GET /api/v1/items.
func (a *api) listItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))

	f := repository.ItemFilter{
		Keyword:  q.Get("keyword"),
		Category: q.Get("category"),
		Location: q.Get("location"),
		Type:     model.ItemType(q.Get("type")),
		Status:   model.ItemStatus(q.Get("status")),
		Page:     page,
		PageSize: pageSize,
	}
	if v := q.Get("time_from"); v != "" {
		f.TimeFrom = &v
	}
	if v := q.Get("time_to"); v != "" {
		f.TimeTo = &v
	}

	items, total, err := a.svc.ListItems(r.Context(), f)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// getItem handles GET /api/v1/items/{id}.
func (a *api) getItem(w http.ResponseWriter, r *http.Request) {
	id, idErr := pathID(r)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	item, err := a.svc.ItemDetail(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, item)
}

// updateItem handles PUT /api/v1/items/{id}.
func (a *api) updateItem(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	itemID, idErr := pathID(r)
	if idErr != nil {
		writeError(w, idErr)
		return
	}

	var body struct {
		Title       string    `json:"title"`
		Description string    `json:"description"`
		Category    string    `json:"category"`
		Location    string    `json:"location"`
		EventTime   time.Time `json:"event_time"`
		Contact     string    `json:"contact"`
		ImageURL    *string   `json:"image_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}

	item, err := a.svc.UpdateItem(r.Context(), service.UpdateItemInput{
		ID:          itemID,
		Title:       body.Title,
		Description: body.Description,
		Category:    body.Category,
		Location:    body.Location,
		EventTime:   body.EventTime,
		Contact:     body.Contact,
		ImageURL:    body.ImageURL,
		Operator:    id,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, item)
}

// deleteItem handles DELETE /api/v1/items/{id} (soft close).
func (a *api) deleteItem(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	itemID, idErr := pathID(r)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	if err := a.svc.SoftClose(r.Context(), itemID, id, "删除/软关闭"); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// submitClaim handles POST /api/v1/items/{id}/claims.
func (a *api) submitClaim(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}

	var body struct {
		Contact     string `json:"contact"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}

	claim, err := a.svc.SubmitClaim(r.Context(), service.SubmitClaimInput{
		ItemID:      itemID,
		ApplicantID: id.ID,
		Role:        id.Role,
		Contact:     body.Contact,
		Description: body.Description,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusCreated, claim)
}

// listClaims handles GET /api/v1/items/{id}/claims.
func (a *api) listClaims(w http.ResponseWriter, r *http.Request) {
	if _, e := requireIdentity(r.Context()); e != nil {
		writeError(w, e)
		return
	}
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	claims, err := a.svc.ListClaims(r.Context(), itemID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"claims": claims})
}

// reviewClaim handles POST /api/v1/claims/{id}/review.
func (a *api) reviewClaim(w http.ResponseWriter, r *http.Request) {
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
		Action  string `json:"action"`
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}

	var approve bool
	switch body.Action {
	case "APPROVE":
		approve = true
	case "REJECT":
		approve = false
	default:
		writeError(w, errs.Validation("action 必须为 APPROVE 或 REJECT", nil))
		return
	}

	claim, err := a.svc.ReviewClaim(r.Context(), service.ReviewClaimInput{
		ClaimID:  claimID,
		Operator: id,
		Approve:  approve,
		Comment:  body.Comment,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, claim)
}

// changeStatus handles PATCH /api/v1/items/{id}/status.
func (a *api) changeStatus(w http.ResponseWriter, r *http.Request) {
	id, e := requireIdentity(r.Context())
	if e != nil {
		writeError(w, e)
		return
	}
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}

	var body struct {
		TargetStatus model.ItemStatus `json:"target_status"`
		Reason       string           `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}

	if !model.ValidItemStatus(body.TargetStatus) {
		writeError(w, errs.Validation("target_status 非法", nil))
		return
	}

	if err := a.svc.ChangeStatus(r.Context(), itemID, body.TargetStatus, id, body.Reason); err != nil {
		writeErr(w, err)
		return
	}
	item, err := a.svc.ItemDetail(r.Context(), itemID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, item)
}

// listLogs handles GET /api/v1/items/{id}/logs.
func (a *api) listLogs(w http.ResponseWriter, r *http.Request) {
	if _, e := requireIdentity(r.Context()); e != nil {
		writeError(w, e)
		return
	}
	itemID, idErr := pathIDAt(r, 2)
	if idErr != nil {
		writeError(w, idErr)
		return
	}
	logs, err := a.svc.ListLogs(r.Context(), itemID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"logs": logs})
}

// pathID extracts the trailing {id} path segment.
func pathID(r *http.Request) (int64, *errs.APIError) {
	return pathIDAt(r, 1)
}

// pathIDAt extracts a numeric segment at the given offset from the end (1 = last).
func pathIDAt(r *http.Request, offsetFromEnd int) (int64, *errs.APIError) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < offsetFromEnd {
		return 0, errs.Validation("缺少资源 ID", nil)
	}
	id, err := strconv.ParseInt(parts[len(parts)-offsetFromEnd], 10, 64)
	if err != nil {
		return 0, errs.Validation("资源 ID 非法", nil)
	}
	return id, nil
}
