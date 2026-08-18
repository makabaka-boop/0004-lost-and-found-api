package httpapi

import (
	"encoding/json"
	"net/http"

	"lostfound/internal/errs"
	"lostfound/internal/model"
	"lostfound/internal/service"
)

// register handles POST /api/v1/auth/register.
func (a *api) register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone    string         `json:"phone"`
		Email    string         `json:"email"`
		Password string         `json:"password"`
		Role     model.UserRole `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}
	result, err := a.svc.Register(r.Context(), service.RegisterInput{
		Phone:    body.Phone,
		Email:    body.Email,
		Password: body.Password,
		Role:     body.Role,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusCreated, result)
}

// login handles POST /api/v1/auth/login.
func (a *api) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, errs.Validation("请求体解析失败", nil))
		return
	}
	result, err := a.svc.Login(r.Context(), service.LoginInput{
		Identifier: body.Identifier,
		Password:   body.Password,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeData(w, http.StatusOK, result)
}
