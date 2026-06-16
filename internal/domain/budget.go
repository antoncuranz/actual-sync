package domain

type Budget struct {
	SyncID   string
	Password string
}

type Account struct {
	ID     string
	Name   string
	Closed bool
}

type Category struct {
	ID   string
	Name string
}
