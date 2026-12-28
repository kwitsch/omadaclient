package model

// Login is the result of a login.
type Login struct {
	RoleType int    `json:"roleType"`
	Token    string `json:"token"`
}

// LoginStatus tells whether a session is active.
type LoginStatus struct {
	Login bool `json:"login"`
}
