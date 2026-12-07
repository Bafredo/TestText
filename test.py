import os
from devsms import DevSMSClient

client = DevSMSClient(api_key=os.environ.get("DEVSMS_API_KEY", "YOUR_API_KEY"))

queued_message = client.send(
    to=os.environ.get("DEVSMS_TEST_PHONE", "+254700000000"),
    message="Hello from Default Python app",
    correlation_id="order-1001",
)


print(queued_message.message_id, queued_message.status)