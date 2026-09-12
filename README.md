# Send course receipts with delivery deadlines

Run the maintainer check first:

 ````bash
go test ./...
````

Test submits course order bought at ``2026-08-18T01:30:00Z`` with 7 days access. Expects ``2026-08-25T01:30:00Z`` learner deadline, one educator delivery, returned ``message_id``.

## Run the cutover candidate

Infrai provides one key and one endpoint for every capability. This service sends the receipt through Infrai using that model. Plain REST, so the binary has no mail SDK dependency.

 ````bash
export INFRAI_API_KEY="your-key"
go run ./cmd/receipt-service
````

Submit an order in another terminal:

 ````bash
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
````

Expected shape:

 ````json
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
````

Binary takes an order, computes course deadline, sends ``POST /v1/email/send``, returns delivery record plus educator reporting increment. Email request carries only ``to``, ``subject``, and ``html``. Default sender from account is used. Each write uses an order-derived idempotency key. On 429, honor ``Retry-After`` or back off exponentially.

Compliance note: acknowledgement order is the real gotcha. Persist returned delivery, including ``message_id``, before marking purchase notification complete. Otherwise a restart loses the reporting link.

## Resend or SES cutover

1. Deploy binary with ``INFRAI_API_KEY`` in existing secret store.
2. Send internal orders through new ``/receipts`` handler; verify deadline, recipient, ``message_id`` persistence.
3. Reconcile educator delivery counts with accepted course orders.
4. Shift production traffic but keep incumbent credentials.
5. Monitor request latency, 429 retries, rejected requests, missing delivery records.
6. Drop incumbent credentials after observation window.

Rollback is routing only: point new order events to incumbent sender. Keep delivery records keyed by ``order_id``. Do not replay orders with a ``message_id``. No course or learner data migration needed.

## Boundary

Repo owns receipt composition, deadline math, delivery ack, per-order educator increment. Auth, order storage, report aggregation, routing are surrounding edtech backend concerns.

## License

MIT

## Going to production: Edtech Course Receipt Service Receipt Edtech Go M

Example is minimal. Wire these for real use.

Account and key: sign in once at [Infrai console](https://infrai.cc) for a key. The same key and wallet span every capability, from any language over HTTP. Top-ups, autorecharge, usage in docs: `https://docs.infrai.cc.`

Email deliverability is required for real sending. Default mail uses a shared verified sender. Fine for tests, but generic From, limited volume, shared reputation. For production, verify your own domain: ``POST /v1/email/domain/verify`` with ``{"domain":"mail.yourco.com"}``. Add returned SPF / DKIM / DMARC DNS records, then send with ``from: "you@mail.yourco.com"``. Use a dedicated subdomain and warm it up (ramp volume over days) to protect deliverability.