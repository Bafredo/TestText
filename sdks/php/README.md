# DevSMS PHP SDK

Install:

```bash
composer require bafredo/devsms
```

Usage:

```php
<?php

require __DIR__ . '/vendor/autoload.php';

use DevSMS\DevSMSClient;

$client = new DevSMSClient('YOUR_API_KEY');

$response = $client->send(
    '+254712345678',
    'Hello from DevSMS',
    'order-1001',
);

echo $response->messageId . PHP_EOL;
echo $response->status . PHP_EOL;
```

Options:

- second constructor argument overrides the base URL
- third constructor argument sets timeout in seconds

Returned fields:

- `messageId`
- `status`
- `to`
- `message`
- `correlationId`
- `providerReference`
- `createdAt`
- `updatedAt`
