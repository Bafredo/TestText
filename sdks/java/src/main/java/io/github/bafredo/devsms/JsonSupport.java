package io.github.bafredo.devsms;

import java.util.LinkedHashMap;
import java.util.Map;

final class JsonSupport {
    private JsonSupport() {}

    static String stringifySendRequest(String to, String message, String correlationId) {
        StringBuilder builder = new StringBuilder();
        builder.append("{");
        builder.append("\"to\":\"").append(escape(to)).append("\"");
        builder.append(",\"message\":\"").append(escape(message)).append("\"");
        if (correlationId != null && !correlationId.isBlank()) {
            builder.append(",\"correlation_id\":\"").append(escape(correlationId)).append("\"");
        }
        builder.append("}");
        return builder.toString();
    }

    static Map<String, String> parseFlatObject(String json) {
        if (json == null || json.trim().isEmpty()) {
            return new LinkedHashMap<>();
        }
        Parser parser = new Parser(json);
        return parser.parseObject();
    }

    private static String escape(String value) {
        StringBuilder builder = new StringBuilder();
        for (int i = 0; i < value.length(); i++) {
            char current = value.charAt(i);
            switch (current) {
                case '\\':
                    builder.append("\\\\");
                    break;
                case '"':
                    builder.append("\\\"");
                    break;
                case '\b':
                    builder.append("\\b");
                    break;
                case '\f':
                    builder.append("\\f");
                    break;
                case '\n':
                    builder.append("\\n");
                    break;
                case '\r':
                    builder.append("\\r");
                    break;
                case '\t':
                    builder.append("\\t");
                    break;
                default:
                    if (current < 0x20) {
                        builder.append(String.format("\\u%04x", (int) current));
                    } else {
                        builder.append(current);
                    }
                    break;
            }
        }
        return builder.toString();
    }

    private static final class Parser {
        private final String json;
        private int index;

        private Parser(String json) {
            this.json = json == null ? "" : json.trim();
        }

        private Map<String, String> parseObject() {
            Map<String, String> values = new LinkedHashMap<>();
            skipWhitespace();
            expect('{');
            skipWhitespace();
            if (peek('}')) {
                index++;
                return values;
            }
            while (index < json.length()) {
                skipWhitespace();
                String key = readString();
                skipWhitespace();
                expect(':');
                skipWhitespace();
                String value = readValue();
                values.put(key, value);
                skipWhitespace();
                if (peek(',')) {
                    index++;
                    continue;
                }
                expect('}');
                return values;
            }
            throw new IllegalArgumentException("Invalid JSON object");
        }

        private String readValue() {
            if (peek('"')) {
                return readString();
            }
            if (peek('n')) {
                expectLiteral("null");
                return null;
            }
            if (peek('t')) {
                expectLiteral("true");
                return "true";
            }
            if (peek('f')) {
                expectLiteral("false");
                return "false";
            }
            int start = index;
            while (index < json.length()) {
                char current = json.charAt(index);
                if (current == ',' || current == '}' || Character.isWhitespace(current)) {
                    break;
                }
                index++;
            }
            return json.substring(start, index);
        }

        private String readString() {
            expect('"');
            StringBuilder builder = new StringBuilder();
            while (index < json.length()) {
                char current = json.charAt(index++);
                if (current == '"') {
                    return builder.toString();
                }
                if (current != '\\') {
                    builder.append(current);
                    continue;
                }
                if (index >= json.length()) {
                    throw new IllegalArgumentException("Invalid JSON escape sequence");
                }
                char escaped = json.charAt(index++);
                switch (escaped) {
                    case '"':
                    case '\\':
                    case '/':
                        builder.append(escaped);
                        break;
                    case 'b':
                        builder.append('\b');
                        break;
                    case 'f':
                        builder.append('\f');
                        break;
                    case 'n':
                        builder.append('\n');
                        break;
                    case 'r':
                        builder.append('\r');
                        break;
                    case 't':
                        builder.append('\t');
                        break;
                    case 'u':
                        if (index + 4 > json.length()) {
                            throw new IllegalArgumentException("Invalid unicode escape sequence");
                        }
                        String hex = json.substring(index, index + 4);
                        builder.append((char) Integer.parseInt(hex, 16));
                        index += 4;
                        break;
                    default:
                        throw new IllegalArgumentException("Unsupported JSON escape sequence");
                }
            }
            throw new IllegalArgumentException("Unterminated JSON string");
        }

        private void expectLiteral(String literal) {
            if (!json.startsWith(literal, index)) {
                throw new IllegalArgumentException("Expected " + literal);
            }
            index += literal.length();
        }

        private void expect(char expected) {
            if (index >= json.length() || json.charAt(index) != expected) {
                throw new IllegalArgumentException("Expected " + expected);
            }
            index++;
        }

        private boolean peek(char expected) {
            return index < json.length() && json.charAt(index) == expected;
        }

        private void skipWhitespace() {
            while (index < json.length() && Character.isWhitespace(json.charAt(index))) {
                index++;
            }
        }
    }
}
