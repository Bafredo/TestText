<?php

declare(strict_types=1);

namespace DevSMS;

final class DevSMSClient
{
    public const DEFAULT_BASE_URL = 'https://devtext.site';

    private string $apiKey;
    private string $baseUrl;
    private int $timeout;

    public function __construct(string $apiKey, ?string $baseUrl = null, int $timeout = 30)
    {
        $apiKey = trim($apiKey);
        if ($apiKey === '') {
            throw new DevSMSError('apiKey is required');
        }

        $this->apiKey = $apiKey;
        $this->baseUrl = rtrim($baseUrl !== null && $baseUrl !== '' ? $baseUrl : self::DEFAULT_BASE_URL, '/');
        $this->timeout = $timeout;
    }

    public function send(string $to, string $message, ?string $correlationId = null): SendSMSResponse
    {
        $to = trim($to);
        $message = trim($message);
        $correlationId = $correlationId !== null ? trim($correlationId) : null;

        if ($to === '') {
            throw new DevSMSError('to is required');
        }
        if ($message === '') {
            throw new DevSMSError('message is required');
        }

        $payload = [
            'to' => $to,
            'message' => $message,
        ];
        if ($correlationId !== null && $correlationId !== '') {
            $payload['correlation_id'] = $correlationId;
        }

        [$statusCode, $responseBody] = $this->request('/v1/sms/send', $payload);
        $decoded = $responseBody !== '' ? json_decode($responseBody, true) : [];
        if (!is_array($decoded)) {
            $decoded = ['raw' => $responseBody];
        }

        if ($statusCode < 200 || $statusCode >= 300) {
            $message = isset($decoded['error']) && is_string($decoded['error'])
                ? $decoded['error']
                : sprintf('DevSMS request failed with status %d', $statusCode);
            throw new DevSMSError($message, $statusCode, $decoded);
        }

        return SendSMSResponse::fromApiPayload($decoded);
    }

    /**
     * @param array<string, mixed> $payload
     * @return array{int, string}
     */
    private function request(string $path, array $payload): array
    {
        $context = stream_context_create([
            'http' => [
                'method' => 'POST',
                'header' => implode("\r\n", [
                    'Content-Type: application/json',
                    'X-API-Key: ' . $this->apiKey,
                ]),
                'content' => json_encode($payload, JSON_THROW_ON_ERROR),
                'ignore_errors' => true,
                'timeout' => $this->timeout,
            ],
        ]);

        $body = @file_get_contents($this->baseUrl . $path, false, $context);
        if ($body === false) {
            $lastError = error_get_last();
            throw new DevSMSError($lastError['message'] ?? 'Unable to reach DevSMS');
        }

        return [$this->extractStatusCode($http_response_header ?? []), $body];
    }

    /**
     * @param list<string> $headers
     */
    private function extractStatusCode(array $headers): int
    {
        foreach ($headers as $header) {
            if (preg_match('/^HTTP\/\S+\s+(\d{3})\b/', $header, $matches) === 1) {
                return (int) $matches[1];
            }
        }

        return 0;
    }
}
