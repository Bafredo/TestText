<?php

declare(strict_types=1);

namespace DevSMS;

final class SendSMSResponse
{
    public string $messageId;
    public string $status;
    public string $to;
    public string $message;
    public ?string $correlationId;
    public ?string $providerReference;
    public ?string $createdAt;
    public ?string $updatedAt;

    /**
     * @param array<string, mixed> $payload
     */
    public static function fromApiPayload(array $payload): self
    {
        $response = new self();
        $response->messageId = (string) ($payload['id'] ?? '');
        $response->status = (string) ($payload['status'] ?? '');
        $response->to = (string) ($payload['to_number'] ?? '');
        $response->message = (string) ($payload['message'] ?? '');
        $response->correlationId = isset($payload['correlation_id']) ? (string) $payload['correlation_id'] : null;
        $response->providerReference = isset($payload['provider_reference']) ? (string) $payload['provider_reference'] : null;
        $response->createdAt = isset($payload['created_at']) ? (string) $payload['created_at'] : null;
        $response->updatedAt = isset($payload['updated_at']) ? (string) $payload['updated_at'] : null;

        return $response;
    }
}
