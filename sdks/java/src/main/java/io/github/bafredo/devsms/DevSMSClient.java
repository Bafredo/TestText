package io.github.bafredo.devsms;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.Map;

public final class DevSMSClient {
    public static final String DEFAULT_BASE_URL = "https://devtext.site";

    private final String apiKey;
    private final String baseUrl;
    private final HttpClient httpClient;

    public DevSMSClient(String apiKey) {
        this(apiKey, DEFAULT_BASE_URL);
    }

    public DevSMSClient(String apiKey, String baseUrl) {
        String trimmedKey = apiKey == null ? "" : apiKey.trim();
        if (trimmedKey.isEmpty()) {
            throw new DevSMSError("apiKey is required");
        }

        this.apiKey = trimmedKey;
        this.baseUrl = (baseUrl == null || baseUrl.isBlank() ? DEFAULT_BASE_URL : baseUrl).replaceAll("/+$", "");
        this.httpClient = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(30))
            .build();
    }

    public SendResponse send(String to, String message) {
        return send(to, message, null);
    }

    public SendResponse send(String to, String message, String correlationId) {
        String trimmedTo = to == null ? "" : to.trim();
        String trimmedMessage = message == null ? "" : message.trim();
        String trimmedCorrelationId = correlationId == null ? null : correlationId.trim();

        if (trimmedTo.isEmpty()) {
            throw new DevSMSError("to is required");
        }
        if (trimmedMessage.isEmpty()) {
            throw new DevSMSError("message is required");
        }

        String payload = JsonSupport.stringifySendRequest(trimmedTo, trimmedMessage, trimmedCorrelationId);

        HttpRequest request = HttpRequest.newBuilder()
            .uri(URI.create(baseUrl + "/v1/sms/send"))
            .timeout(Duration.ofSeconds(30))
            .header("Content-Type", "application/json")
            .header("X-API-Key", apiKey)
            .POST(HttpRequest.BodyPublishers.ofString(payload))
            .build();

        HttpResponse<String> response;
        try {
            response = httpClient.send(request, HttpResponse.BodyHandlers.ofString());
        } catch (IOException | InterruptedException exc) {
            if (exc instanceof InterruptedException) {
                Thread.currentThread().interrupt();
            }
            throw new DevSMSError(exc.getMessage());
        }

        Map<String, String> details;
        try {
            details = JsonSupport.parseFlatObject(response.body());
        } catch (IllegalArgumentException exc) {
            details = Map.of();
        }
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            String error = details.getOrDefault("error", "DevSMS request failed with status " + response.statusCode());
            throw new DevSMSError(error, response.statusCode(), details);
        }

        return new SendResponse(
            details.getOrDefault("id", ""),
            details.getOrDefault("status", ""),
            details.getOrDefault("to_number", ""),
            details.getOrDefault("message", ""),
            details.get("correlation_id"),
            details.get("provider_reference"),
            details.get("created_at"),
            details.get("updated_at")
        );
    }
}
