# DevSMS SDKs

This workspace contains the first official DevSMS client SDKs for:

- `@bafredo/devsms` for Node.js
- `bafredo-devsms` for Python
- `bafredo/devsms` for PHP
- `github.com/Bafredo/devsms-go` for Go
- `io.github.bafredo:devsms` for Java

Version `0.1.0` is intentionally small and fully aligned across languages:

- initialize with an API key
- optionally override the base URL
- call one `send` function
- return the same normalized send result

The shared send contract is:

Request:

```json
{
  "to": "+254712345678",
  "message": "Hello from DevSMS",
  "correlation_id": "order-1001"
}
```

Response:

```json
{
  "messageId": "<MESSAGE_ID>",
  "status": "queued",
  "to": "+254712345678",
  "message": "Hello from DevSMS",
  "correlationId": "order-1001",
  "providerReference": null,
  "createdAt": "2026-03-31T10:15:00Z",
  "updatedAt": "2026-03-31T10:15:00Z"
}
```

Registry and repo publishing steps are documented in [PUBLISHING.md](/home/fred/Desktop/Persnal/testtext/sdks/PUBLISHING.md).
