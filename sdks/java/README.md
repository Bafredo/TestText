# DevSMS Java SDK

Maven:

```xml
<dependency>
  <groupId>io.github.bafredo</groupId>
  <artifactId>devsms</artifactId>
  <version>0.1.0</version>
</dependency>
```

Usage:

```java
import io.github.bafredo.devsms.DevSMSClient;
import io.github.bafredo.devsms.SendResponse;

public class Example {
    public static void main(String[] args) {
        DevSMSClient client = new DevSMSClient("YOUR_API_KEY");

        SendResponse response = client.send(
            "+254712345678",
            "Hello from DevSMS",
            "order-1001"
        );

        System.out.println(response.getMessageId());
        System.out.println(response.getStatus());
    }
}
```

Options:

- the second constructor argument overrides the base URL

Returned fields:

- `messageId`
- `status`
- `to`
- `message`
- `correlationId`
- `providerReference`
- `createdAt`
- `updatedAt`
