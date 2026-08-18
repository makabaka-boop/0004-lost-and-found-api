package model

import (
	"regexp"
	"strings"
	"time"
)

const (
	MaxTitleLen       = 64
	MaxDescriptionLen = 1000
	MaxLocationLen    = 128
)

var (
	phoneRe = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	emailRe = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
)

// ValidContact reports whether the contact is a legal mobile phone number or email.
func ValidContact(c string) bool {
	c = strings.TrimSpace(c)
	return phoneRe.MatchString(c) || emailRe.MatchString(c)
}

// ValidateContact returns a message when the contact is invalid.
func ValidateContact(c string) string {
	if strings.TrimSpace(c) == "" {
		return "联系方式不能为空"
	}
	if !ValidContact(c) {
		return "联系方式必须为合法手机号或邮箱"
	}
	return ""
}

// NotFutureTime ensures event_time is not later than the current instant.
func NotFutureTime(t time.Time) bool {
	return !t.After(time.Now())
}

// ValidatableError is a small helper collecting field errors for validation.
type ValidatableError struct {
	Fields map[string]string `json:"fields"`
}

func (e *ValidatableError) Add(field, msg string) {
	if e.Fields == nil {
		e.Fields = map[string]string{}
	}
	e.Fields[field] = msg
}

// ValidateMaterial returns a message when supplementary material content is invalid.
func ValidateMaterial(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return "材料内容不能为空"
	}
	if len([]rune(content)) > MaxDescriptionLen {
		return "材料内容不能超过 1000 字"
	}
	return ""
}

func (e *ValidatableError) HasErrors() bool { return len(e.Fields) > 0 }
