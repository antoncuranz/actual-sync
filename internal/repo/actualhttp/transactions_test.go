package actualhttp

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"actual-sync/internal/domain"

	json "github.com/goccy/go-json"
)

func TestListTransactionsDecodesNestedSubtransactions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"parent","account":"acct","category":"cat-parent","date":"2026-06-01","amount":100,"notes":"parent-notes","subtransactions":[{"id":"child","account":"acct","category":"cat-child","date":"2026-06-01","amount":40,"notes":"child-notes"}]}]}`))
	}))
	defer server.Close()

	client := New(server.URL, "key", time.Second)
	transactions, err := client.ListTransactions(context.Background(), domain.Budget{SyncID: "budget"}, "acct", "2026-06-01", "2026-06-30")
	if err != nil {
		t.Fatalf("list transactions failed: %v", err)
	}
	if len(transactions) != 2 {
		t.Fatalf("expected parent and child, got %+v", transactions)
	}
	if transactions[0].ID != "parent" || transactions[0].Parent != nil {
		t.Fatalf("unexpected parent transaction: %+v", transactions[0])
	}
	if transactions[1].ID != "child" || transactions[1].Parent == nil || transactions[1].Parent.ID != "parent" {
		t.Fatalf("unexpected child transaction: %+v", transactions[1])
	}
}

func TestListPayeesDecodesIDsAndNames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"payee-1","name":"Coffee Shop"}]}`))
	}))
	defer server.Close()

	client := New(server.URL, "key", time.Second)
	payees, err := client.ListPayees(context.Background(), domain.Budget{SyncID: "budget"})
	if err != nil {
		t.Fatalf("list payees failed: %v", err)
	}
	if len(payees) != 1 || payees[0].ID != "payee-1" || payees[0].Name != "Coffee Shop" {
		t.Fatalf("unexpected payees: %+v", payees)
	}
}

func TestToDomainTransactionChildUsesParentFallbacks(t *testing.T) {
	parent := domain.Transaction{ID: "parent", AccountID: "acct", Date: "2026-06-01"}
	child := toDomainTransaction(transactionDTO{ID: "child", Amount: 50}, &parent)
	if child.AccountID != "acct" {
		t.Fatalf("expected parent account fallback, got %q", child.AccountID)
	}
	if child.Date != "2026-06-01" {
		t.Fatalf("expected parent date fallback, got %q", child.Date)
	}
	if child.Parent == nil || child.Parent.ID != "parent" {
		t.Fatalf("expected parent relationship, got %+v", child.Parent)
	}
}

func TestCreateTransactionDTOFromDomainStaysFlat(t *testing.T) {
	parent := domain.Transaction{ID: "parent", Notes: "parent-notes"}
	transaction := domain.Transaction{ID: "child", AccountID: "acct", Date: "2026-06-01", Parent: &parent, PayeeName: "Coffee Shop"}
	payload := createTransactionDTOFromDomain(transaction)
	if len(payload.Subtransactions) != 0 {
		t.Fatalf("expected flat payload, got %+v", payload.Subtransactions)
	}
	if payload.ParentID != "" || payload.IsChild || payload.IsParent {
		t.Fatalf("expected no relationship fields in payload, got %+v", payload)
	}
	if payload.PayeeName != "Coffee Shop" || payload.Payee != "" {
		t.Fatalf("expected create payload payee_name only, got %+v", payload)
	}
}

func TestCreateAndUpdatePayloadsDoNotContainNestedSubtransactions(t *testing.T) {
	bodies := make([]string, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPatch {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			bodies = append(bodies, string(body))
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"message":"ok"}`))
	}))
	defer server.Close()

	client := New(server.URL, "key", time.Second)
	budget := domain.Budget{SyncID: "budget"}
	parent := domain.Transaction{ID: "parent", Notes: "parent-notes"}
	transaction := domain.Transaction{ID: "child", AccountID: "acct", Date: "2026-06-01", Parent: &parent, PayeeID: "target-payee", PayeeName: "Coffee Shop"}

	if err := client.CreateTransaction(context.Background(), budget, "acct", transaction); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if err := client.UpdateTransaction(context.Background(), budget, "child", transaction); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("expected 2 request bodies, got %d", len(bodies))
	}
	for _, body := range bodies {
		if strings.Contains(body, "subtransactions") || strings.Contains(body, "parent_id") || strings.Contains(body, "is_child") || strings.Contains(body, "is_parent") {
			t.Fatalf("expected flat payload, got %s", body)
		}
		var request map[string]transactionDTO
		if err := json.NewDecoder(bytes.NewBufferString(body)).Decode(&request); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
	}
	if !strings.Contains(bodies[0], `"payee_name":"Coffee Shop"`) || strings.Contains(bodies[0], `"payee":"`) {
		t.Fatalf("expected create payload to use payee_name only, got %s", bodies[0])
	}
	if strings.Contains(bodies[1], `"payee_name":`) || !strings.Contains(bodies[1], `"payee":"target-payee"`) {
		t.Fatalf("expected update payload to use payee only, got %s", bodies[1])
	}
}
