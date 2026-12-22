package model

import "slices"

type Role string

const (
	Customer Role = "CUSTOMER"
	Owner    Role = "OWNER"
	Verifier Role = "VERIFIER"
	Admin    Role = "ADMIN"
	Super    Role = "SUPER_ADMIN"
)

type Principal struct {
	ID    int64    `json:"id,string"`
	Roles []string `json:"roles"`
}

func (p Principal) Has(r Role) bool {
	return slices.Contains(p.Roles, string(r)) || r == Admin && slices.Contains(p.Roles, string(Super))
}
