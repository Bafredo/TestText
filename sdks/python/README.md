# DevSMS Python SDK

Package: `bafredo-devsms`

## Install

```bash
pip install bafredo-devsms
```

## Usage

```python
from devsms import DevSMSClient

client = DevSMSClient(api_key="YOUR_API_KEY")

response = client.send(
    to="+254712345678",
    message="Hello from Python",
    correlation_id="order-1001",
)

print(response.message_id, response.status)
```
