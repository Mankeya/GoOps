# WebSocket sketches

## Envelope
```json
{ "type": "check.result", "version": 1, "id": "01HZ...", "ts": "2026-05-01T12:00:00Z", "data": { } }
```
- `id` is monotonic or sortable (ULID/UUIDv7) so clients can detect gaps. Unknown `type` -> ignore + log, never crash.

## Handshake and auth
Client obtains a short-lived ticket via authenticated REST (`POST /api/v1/ws-tickets`), connects with the ticket (header or first message), server validates, binds the connection to the user, and applies the same authorization as REST to every subscription.

## Subscriptions
Client sends `{ "type": "subscribe", "data": { "topics": ["devices", "incidents"] } }`. Server filters per permission. No topic = nothing is sent.

## Liveness
Server ping every ~20-30 s (protocol ping), closes after missed pongs. Client treats "no message and no ping for N s" as disconnected and shows a stale-data state in the UI.

## Reconnect (client)
Backoff 1 s, 2 s, 4 s ... capped at 30 s, with full jitter. After reconnect: refetch snapshots via REST, then apply live events newer than the snapshot. Reset backoff after a stable connection (e.g. 60 s).

## Limits
Max message size (e.g. 64 KiB), bounded outbound queue per connection (drop oldest or close with code 1008/1013), max connections per user.

## Close codes
Use standard codes: 1000 normal, 1001 going away, 1008 policy violation (auth), 1011 server error, 1013 try again later.
