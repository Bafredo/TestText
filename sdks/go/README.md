# DevSMS Go SDK

Install:

```bash
go get github.com/Bafredo/devsms-go@v0.1.0
```

Usage:

```go
package main

import (
	"context"
	"fmt"

	"github.com/Bafredo/devsms-go"
)

func main() {
	client, err := devsms.New("YOUR_API_KEY", nil)
	if err != nil {
		panic(err)
	}

	response, err := client.Send(context.Background(), devsms.SendRequest{
		To:            "+254712345678",
		Message:       "Hello from DevSMS",
		CorrelationID: "order-1001",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(response.MessageID, response.Status)
}
```

Options:

- use `Options.BaseURL` to point at another environment
- use `Options.HTTPClient` to reuse your own client or transport

Returned fields:

- `MessageID`
- `Status`
- `To`
- `Message`
- `CorrelationID`
- `ProviderReference`
- `CreatedAt`
- `UpdatedAt`
