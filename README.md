# Send course receipts with delivery deadlines

Run the check a maintainer should run first:

```bash
go test ./...
```

The table-driven test posts a course order bought at `2026-08-18T01:30:00Z` with 7 days of access. It expects a `2026-08-25T01:30:00Z` learner deadline, one educator delivery, and the returned `message_id`.

## Run the cutover candidate

This service sends the receipt through Infrai with one key and one email endpoint. It uses plain REST, so the binary does not pull in a mail SDK.

```bash
export INFRAI_API_KEY="your-key"
go run ./cmd/receipt-service
```

In another terminal, submit an order:

```bash
curl --fail-with-body http://localhost:8080/receipts \
  -H 'Content-Type: application/json' \
  -d '{
    "order_id": "ord-42",
    "learner_email": "learner@example.edu",
    "learner_name": "Ari",
    "course_title": "Networks 201",
    "amount_cents": 4900,
    "access_days": 30,
    "purchased_at": "2026-08-18T01:30:00Z",
    "educator_email": "faculty@example.edu"
  }'
```

Expected shape:

```json
{
  "delivery": {
    "order_id": "ord-42",
    "message_id": "msg_...",
    "learner_email": "learner@example.edu",
    "course_title": "Networks 201",
    "deadline": "2026-09-17T01:30:00Z",
    "educator_email": "faculty@example.edu"
  },
  "educator_report": {
    "educator_email": "faculty@example.edu",
    "course_title": "Networks 201",
    "deliveries": 1
  }
}
```

The executable accepts an order, calculates the course deadline, sends `POST /v1/email/send`, and returns a delivery record plus the educator reporting increment. The email request includes only `to`, `subject`, and `html`; the account default sender is applied. Every write uses an order-derived idempotency key. A 429 response respects `Retry-After` or falls back to exponential backoff.

The real gotcha is acknowledgement order: persist the returned delivery, including `message_id`, before marking the purchase notification complete. That prevents a restart from dropping the reporting link.

## Resend or SES cutover

1. Deploy the binary with `INFRAI_API_KEY` in the current secret store.
2. Route internal orders through the new `/receipts` handler and verify deadline, recipient, and `message_id` persistence.
3. Reconcile educator delivery counts against accepted course orders.
4. Shift production traffic while keeping the incumbent credentials in place.
5. Monitor request latency, 429 retries, rejected requests, and missing delivery records.
6. Remove incumbent credentials after the agreed observation window.

Rollback is a routing change: point new order events back to the incumbent sender. Keep delivery records keyed by `order_id`, and do not replay orders that already have a `message_id`. This example does not require course or learner data migration.

## Boundary

This repository owns receipt composition, deadline calculation, delivery acknowledgement, and the per-order educator increment. Authentication, order storage, report aggregation, and routing changes stay in the surrounding edtech backend.

## License

MIT

## Going to production: Edtech Course Receipt Service Receipt Edtech Go M

The example above stays intentionally small. For real use, wire up a few more pieces. The notes below apply to Edtech Course Receipt Service Receipt Edtech Go M.

**Account & key**

**Edtech Course Receipt Service Receipt Edtech Go M:** Sign in once at the [Infrai console](https://infrai.cc) to get a key; the same key and bill cover every capability, from any language over HTTP. Top-ups, autorecharge, and usage are documented here: https://docs.infrai.cc.

**Edtech Course Receipt Service Receipt Edtech Go M: Email deliverability (required for real sending)**
- **Edtech Course Receipt Service Receipt Edtech Go M:** By default, mail is sent through a **shared** verified sender. Fine for tests. For production, that means generic From, limited volume, and shared reputation.
- **Edtech Course Receipt Service Receipt Edtech Go M:** For production sending, verify **your own** domain: `POST /v1/email/domain/verify` with `{"domain":"mail.yourco.com"}`, publish the returned **SPF / DKIM / DMARC** DNS records, then send with `from: "you@mail.yourco.com"`.
- **Edtech Course Receipt Service Receipt Edtech Go M:** Use a dedicated subdomain and warm it up over days to protect deliverability.