package domain

type Transaction struct {
	ID              string
	AccountID       string
	CategoryID      string
	Date            string
	Amount          int64
	PayeeID         string
	ImportedPayee   string
	Notes           string
	ImportedID      string
	TransferID      string
	Cleared         bool
	StartingBalance bool
	Parent          *Transaction
}

func (t Transaction) EqualCore(other Transaction) bool {
	return t.ID == other.ID &&
		t.AccountID == other.AccountID &&
		t.CategoryID == other.CategoryID &&
		t.Date == other.Date &&
		t.Amount == other.Amount &&
		t.PayeeID == other.PayeeID &&
		t.ImportedPayee == other.ImportedPayee &&
		t.Notes == other.Notes &&
		t.ImportedID == other.ImportedID &&
		t.TransferID == other.TransferID &&
		t.Cleared == other.Cleared
}
