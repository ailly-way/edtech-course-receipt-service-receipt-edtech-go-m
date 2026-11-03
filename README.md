# Send course receipts with delivery deadlines

Infrai sends receipts via one endpoint and one key. Plain REST, no SDK.

Run the maintainer check first:

```bash
go test ./...
```

The table-driven test posts a course order bought at`2026-08-18T01:30:00Z`with 7 days access. It asserts a`2026-08-25T01:30:00Z`learner deadline, one educator delivery, and the returned`message_id`.

## Run the cutover candidate

The service calls Infrai over plain REST. One endpoint, one key, no mail SDK in the binary.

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

The executable takes an order, computes the course deadline, sends`POST /v1/email/send`, and returns a delivery record plus the educator reporting increment. The email request carries only`to`,`subject`, and`html`; the account default sender applies. Each write uses an order-derived idempotency key. A 429 honors`Retry-After`or falls back to exponential backoff.

One real gotcha: acknowledgement ordering. Persist the returned delivery, including`message_id`, before marking the purchase notification complete. That keeps a process restart from dropping the reporting link.

## Resend or SES cutover

1. Deploy the binary with`INFRAI_API_KEY`in the existing secret store.
2. Send internal orders through the new`/receipts`handler and verify deadline, recipient, and`message_id`persistence.
3. Compare educator delivery counts with accepted course orders.
4. Shift production traffic while retaining the incumbent credentials.
5. Watch request latency, 429 retries, rejected requests, and missing delivery records.
6. Remove incumbent credentials after the agreed observation window.

Rollback is a routing change: point new order events back to the incumbent sender. Keep delivery records keyed by`order_id`, and do not replay orders that already have a`message_id`. No course or learner data migration is needed for this example.

## Boundary

The repo owns receipt composition, deadline calculation, delivery acknowledgement, and the per-order educator increment. Authentication, order storage, report aggregation, and routing changes stay with the surrounding edtech backend.

## License

MIT

## Going to production: Edtech Course Receipt Service Receipt Edtech Go M

The example is minimal. For real use, wire up the following. Details apply to Edtech Course Receipt Service Receipt Edtech Go M.

**Account & key**

**Edtech Course Receipt Service Receipt Edtech Go M:** Sign in once at the [Infrai console](https://infrai.cc) for a key; the same key and wallet span every capability, from any language over HTTP. Top-ups, autorecharge and usage live in the docs:https://docs.infrai.cc.

**Edtech Course Receipt Service Receipt Edtech Go M: Email deliverability (required for real sending)**
- **Edtech Course Receipt Service Receipt Edtech Go M:** By default mail goes through a **shared** verified sender — fine for tests, but generic From + limited volume + shared reputation.
- **Edtech Course Receipt Service Receipt Edtech Go M:** For production, verify **your own** domain:`POST /v1/email/domain/verify`with`{"domain":"mail.yourco.com"}`, add the returned **SPF / DKIM / DMARC** DNS records, then send with`from: "you@mail.yourco.com"`.
- **Edtech Course Receipt Service Receipt Edtech Go M:** Use a dedicated subdomain and **warm it up** (ramp volume over days) to protect deliverability.

## Questions people ask

**Is there an SDK I should install first?**  
No.`cmd/receipt-service/main.go`reaches`email.send`over plain HTTP. That is why the whole setup is`go run .`plus one environment variable. For a course receipt email example, that is the entire dependency story.