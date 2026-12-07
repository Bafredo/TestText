# DevSMS Node.js SDK

Package: `@bafredo/devsms`

## Install

```bash
npm install @bafredo/devsms
```

## Usage

```js
import { DevSMSClient } from "@bafredo/devsms";

const client = new DevSMSClient(process.env.DEVSMS_API_KEY);

const response = await client.send({
  to: "+254712345678",
  message: "Hello from Node.js",
  correlationId: "order-1001",
});

console.log(response.messageId, response.status);
```
