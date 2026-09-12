package receipt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReceiptSenderCourseDeadlineAndReport(t *testing.T) {
	purchased := time.Date(2026, time.August, 18, 9, 30, 0, 0, time.FixedZone("CST", 8*60*60))
	tests := []struct {
		name       string
		accessDays int
		want       string
	}{
		{name: "one week cohort", accessDays: 7, want: "2026-08-25T01:30:00Z"},
		{name: "thirty day course", accessDays: 30, want: "2026-09-17T01:30:00Z"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodPost || r.URL.Path != emailSendPath {
					t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Idempotency-Key") != "course-order-ord-42" {
					t.Fatal("missing authentication or idempotency header")
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if len(body) != 3 || body["to"] != "learner@example.edu" {
					t.Fatalf("unexpected email body: %#v", body)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true,"data":{"message_id":"msg-123"},"error":null,"metadata":{}}`))
			}))
			defer server.Close()

			sender := ReceiptSender{Client: &Client{BaseURL: server.URL, APIKey: "test-key", HTTPClient: server.Client()}}
			result, err := sender.Send(context.Background(), CourseOrder{
				OrderID: "ord-42", LearnerEmail: "learner@example.edu", LearnerName: "Ari",
				CourseTitle: "Networks 201", AmountCents: 4900, AccessDays: tt.accessDays,
				PurchasedAt: purchased, EducatorEmail: "faculty@example.edu",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := result.Delivery.Deadline.Format(time.RFC3339); got != tt.want {
				t.Fatalf("deadline = %s, want %s", got, tt.want)
			}
			if result.Delivery.MessageID != "msg-123" || result.Report.Deliveries != 1 || calls != 1 {
				t.Fatalf("unexpected result: %#v, calls=%d", result, calls)
			}
		})
	}
}

func TestClientRetriesRateLimitAfterEnvelope(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"ok":false,"data":null,"error":{"code":"RATE_LIMITED","message":"retry later"},"metadata":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"data":{"message_id":"msg-retried"},"error":null,"metadata":{}}`))
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL, APIKey: "test-key", HTTPClient: server.Client(), MaxRetries: 1}
	result, err := client.SendEmail(context.Background(), sendEmailRequest{To: "a@example.edu", Subject: "Receipt", HTML: "<p>paid</p>"}, "order-1")
	if err != nil {
		t.Fatal(err)
	}
	if result.MessageID != "msg-retried" || calls != 2 {
		t.Fatalf("result = %#v, calls = %d", result, calls)
	}
}
