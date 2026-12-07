package io.github.bafredo.devsms;

public final class SendResponse {
    private final String messageId;
    private final String status;
    private final String to;
    private final String message;
    private final String correlationId;
    private final String providerReference;
    private final String createdAt;
    private final String updatedAt;

    public SendResponse(
        String messageId,
        String status,
        String to,
        String message,
        String correlationId,
        String providerReference,
        String createdAt,
        String updatedAt
    ) {
        this.messageId = messageId;
        this.status = status;
        this.to = to;
        this.message = message;
        this.correlationId = correlationId;
        this.providerReference = providerReference;
        this.createdAt = createdAt;
        this.updatedAt = updatedAt;
    }

    public String getMessageId() {
        return messageId;
    }

    public String getStatus() {
        return status;
    }

    public String getTo() {
        return to;
    }

    public String getMessage() {
        return message;
    }

    public String getCorrelationId() {
        return correlationId;
    }

    public String getProviderReference() {
        return providerReference;
    }

    public String getCreatedAt() {
        return createdAt;
    }

    public String getUpdatedAt() {
        return updatedAt;
    }
}
