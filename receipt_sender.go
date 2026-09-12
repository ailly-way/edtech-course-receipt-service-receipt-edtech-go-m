package receipt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const emailSendPath = "/v1/email/send"

type CourseOrder struct {
	OrderID       string    `json:"order_id"`
	LearnerEmail  string    `json:"learner_email"`
	LearnerName   string    `json:"learner_name"`
	CourseTitle   string    `json:"course_title"`
	AmountCents   int       `json:"amount_cents"`
	AccessDays    int       `json:"access_days"`
	PurchasedAt   time.Time `json:"purchased_at"`
	EducatorEmail string    `json:"educator_email"`
}

type Delivery struct {
	OrderID       string    `json:"order_id"`
	MessageID     string    `json:"message_id"`
	LearnerEmail  string    `json:"learner_email"`
	CourseTitle   string    `json:"course_title"`
	Deadline      time.Time `json:"deadline"`
	EducatorEmail string    `json:"educator_email"`
}

type EducatorReport struct {
	EducatorEmail string `json:"educator_email"`
	CourseTitle   string `json:"course_title"`
	Deliveries    int    `json:"deliveries"`
}

type ReceiptResult struct {
	Delivery Delivery       `json:"delivery"`
	Report   EducatorReport `json:"educator_report"`
}

type APIError struct {
	Status int
	Code   string
	Detail string
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return e.Detail
	}
	return e.Code + ": " + e.Detail
}

type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	MaxRetries int
	Sleep      func(context.Context, time.Duration) error
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Hint    string `json:"hint"`
	} `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type sendEmailRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

type sendEmailResponse struct {
	MessageID string `json:"message_id"`
}

func (c *Client) SendEmail(ctx context.Context, request sendEmailRequest, idempotencyKey string) (sendEmailResponse, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return sendEmailResponse{}, err
	}

	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	sleep := c.Sleep
	if sleep == nil {
		sleep = sleepContext
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+emailSendPath, bytes.NewReader(body))
		if err != nil {
			return sendEmailResponse{}, err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", idempotencyKey)

		res, err := client.Do(req)
		if err != nil {
			return sendEmailResponse{}, fmt.Errorf("send receipt: %w", err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if readErr != nil {
			return sendEmailResponse{}, fmt.Errorf("read response: %w", readErr)
		}

		var env envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return sendEmailResponse{}, fmt.Errorf("decode response: %w", err)
		}
		if !env.OK {
			if res.StatusCode == http.StatusTooManyRequests && attempt < c.MaxRetries {
				if err := sleep(ctx, retryDelay(res.Header.Get("Retry-After"), attempt)); err != nil {
					return sendEmailResponse{}, err
				}
				continue
			}
			apiErr := &APIError{Status: res.StatusCode, Detail: http.StatusText(res.StatusCode)}
			if env.Error != nil {
				apiErr.Code = env.Error.Code
				apiErr.Detail = env.Error.Message
				if apiErr.Detail == "" {
					apiErr.Detail = env.Error.Hint
				}
			}
			return sendEmailResponse{}, apiErr
		}
		if res.StatusCode >= http.StatusInternalServerError {
			return sendEmailResponse{}, &APIError{Status: res.StatusCode, Detail: http.StatusText(res.StatusCode)}
		}

		var sent sendEmailResponse
		if err := json.Unmarshal(env.Data, &sent); err != nil {
			return sendEmailResponse{}, fmt.Errorf("decode email result: %w", err)
		}
		if sent.MessageID == "" {
			return sendEmailResponse{}, errors.New("email result has no message_id")
		}
		return sent, nil
	}
}

type ReceiptSender struct {
	Client *Client
}

func (s ReceiptSender) Send(ctx context.Context, order CourseOrder) (ReceiptResult, error) {
	if err := validateOrder(order); err != nil {
		return ReceiptResult{}, err
	}
	deadline := order.PurchasedAt.UTC().AddDate(0, 0, order.AccessDays)
	htmlBody, err := renderReceipt(order, deadline)
	if err != nil {
		return ReceiptResult{}, err
	}
	sent, err := s.Client.SendEmail(ctx, sendEmailRequest{
		To:      order.LearnerEmail,
		Subject: "Receipt for " + order.CourseTitle,
		HTML:    htmlBody,
	}, "course-order-"+order.OrderID)
	if err != nil {
		return ReceiptResult{}, err
	}
	return ReceiptResult{
		Delivery: Delivery{
			OrderID: order.OrderID, MessageID: sent.MessageID, LearnerEmail: order.LearnerEmail,
			CourseTitle: order.CourseTitle, Deadline: deadline, EducatorEmail: order.EducatorEmail,
		},
		Report: EducatorReport{EducatorEmail: order.EducatorEmail, CourseTitle: order.CourseTitle, Deliveries: 1},
	}, nil
}

func validateOrder(order CourseOrder) error {
	switch {
	case order.OrderID == "":
		return errors.New("order_id is required")
	case order.LearnerEmail == "":
		return errors.New("learner_email is required")
	case order.CourseTitle == "":
		return errors.New("course_title is required")
	case order.AccessDays <= 0:
		return errors.New("access_days must be positive")
	case order.PurchasedAt.IsZero():
		return errors.New("purchased_at is required")
	case order.EducatorEmail == "":
		return errors.New("educator_email is required")
	default:
		return nil
	}
}

var receiptTemplate = template.Must(template.New("receipt").Parse(`<!doctype html><html><body><h1>Course receipt</h1><p>Hello {{.LearnerName}},</p><p>Order {{.OrderID}} confirms access to <strong>{{.CourseTitle}}</strong>.</p><p>Paid: {{.Amount}}</p><p>Complete the course by {{.Deadline}} UTC.</p></body></html>`))

func renderReceipt(order CourseOrder, deadline time.Time) (string, error) {
	var out bytes.Buffer
	err := receiptTemplate.Execute(&out, struct {
		LearnerName string
		OrderID     string
		CourseTitle string
		Amount      string
		Deadline    string
	}{order.LearnerName, order.OrderID, order.CourseTitle, formatUSD(order.AmountCents), deadline.Format(time.RFC3339)})
	return out.String(), err
}

func formatUSD(cents int) string {
	return "$" + strconv.Itoa(cents/100) + "." + fmt.Sprintf("%02d", cents%100)
}

func retryDelay(header string, attempt int) time.Duration {
	if seconds, err := strconv.Atoi(header); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Second * time.Duration(1<<attempt)
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
