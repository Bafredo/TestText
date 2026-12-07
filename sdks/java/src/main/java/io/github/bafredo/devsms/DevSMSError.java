package io.github.bafredo.devsms;

import java.util.Collections;
import java.util.Map;

public final class DevSMSError extends RuntimeException {
    private final int statusCode;
    private final Map<String, String> details;

    public DevSMSError(String message) {
        this(message, 0, Collections.emptyMap());
    }

    public DevSMSError(String message, int statusCode, Map<String, String> details) {
        super(message);
        this.statusCode = statusCode;
        this.details = details == null ? Collections.emptyMap() : Collections.unmodifiableMap(details);
    }

    public int getStatusCode() {
        return statusCode;
    }

    public Map<String, String> getDetails() {
        return details;
    }
}
