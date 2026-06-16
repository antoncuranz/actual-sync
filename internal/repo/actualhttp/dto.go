package actualhttp

type listResponse[T any] struct {
	Data []T `json:"data"`
}

type messageResponse struct {
	Message string `json:"message"`
}

type accountDTO struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Closed bool   `json:"closed"`
}

type categoryDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type payeeDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type transactionDTO struct {
	ID                  string           `json:"id,omitempty"`
	Account             string           `json:"account"`
	Category            string           `json:"category,omitempty"`
	Date                string           `json:"date"`
	Amount              int64            `json:"amount,omitempty"`
	Payee               string           `json:"payee,omitempty"`
	PayeeName           string           `json:"payee_name,omitempty"`
	ImportedPayee       string           `json:"imported_payee,omitempty"`
	Notes               string           `json:"notes,omitempty"`
	ImportedID          string           `json:"imported_id,omitempty"`
	TransferID          string           `json:"transfer_id,omitempty"`
	Cleared             bool             `json:"cleared,omitempty"`
	StartingBalanceFlag bool             `json:"starting_balance_flag,omitempty"`
	IsParent            bool             `json:"is_parent,omitempty"`
	IsChild             bool             `json:"is_child,omitempty"`
	ParentID            string           `json:"parent_id,omitempty"`
	Subtransactions     []transactionDTO `json:"subtransactions,omitempty"`
}

type createTransactionRequest struct {
	Transaction transactionDTO `json:"transaction"`
}

type updateTransactionRequest struct {
	Transaction transactionDTO `json:"transaction"`
}
