package model

// ItemType is the kind of a lost-and-found record.
type ItemType string

const (
	TypeFound ItemType = "FOUND"
	TypeLost  ItemType = "LOST"
)

// ItemStatus reflects the lifecycle state of an item.
type ItemStatus string

const (
	StatusOpen         ItemStatus = "OPEN"
	StatusClaimPending ItemStatus = "CLAIM_PENDING"
	StatusClaimed      ItemStatus = "CLAIMED"
	StatusClosed       ItemStatus = "CLOSED"
)

// ClaimStatus reflects the review state of a claim application.
type ClaimStatus string

const (
	ClaimPending   ClaimStatus = "PENDING"
	ClaimApproved  ClaimStatus = "APPROVED"
	ClaimRejected  ClaimStatus = "REJECTED"
	ClaimCancelled ClaimStatus = "CANCELLED"
)

// UserRole distinguishes administrators from regular users.
type UserRole string

const (
	RoleAdmin UserRole = "ADMIN"
	RoleUser  UserRole = "USER"
)

// LogResult indicates whether a transition was applied or blocked.
type LogResult string

const (
	ResultSuccess LogResult = "SUCCESS"
	ResultBlocked LogResult = "BLOCKED"
)

var validCategories = map[string]bool{
	"证件":   true,
	"电子产品": true,
	"箱包":   true,
	"衣物":   true,
	"钥匙":   true,
	"其他":   true,
}

var validItemTypes = map[ItemType]bool{TypeFound: true, TypeLost: true}
var validItemStatuses = map[ItemStatus]bool{
	StatusOpen: true, StatusClaimPending: true, StatusClaimed: true, StatusClosed: true,
}
var validUserRoles = map[UserRole]bool{RoleAdmin: true, RoleUser: true}

func ValidCategory(c string) bool       { return validCategories[c] }
func ValidItemType(t ItemType) bool     { return validItemTypes[t] }
func ValidItemStatus(s ItemStatus) bool { return validItemStatuses[s] }
func ValidUserRole(r UserRole) bool     { return validUserRoles[r] }

// AllowedTransitions defines the legal item state transitions.
var AllowedTransitions = map[ItemStatus]map[ItemStatus]bool{
	StatusOpen: {
		StatusClaimPending: true,
		StatusClosed:       true,
	},
	StatusClaimPending: {
		StatusClaimed: true,
		StatusOpen:    true,
		StatusClosed:  true,
	},
	StatusClosed: {
		StatusOpen: true,
	},
	StatusClaimed: {},
}

// CanTransition reports whether moving from one item status to another is legal.
func CanTransition(from, to ItemStatus) bool {
	targets, ok := AllowedTransitions[from]
	if !ok {
		return false
	}
	return targets[to]
}
