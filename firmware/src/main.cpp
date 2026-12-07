#include <Arduino.h>
#include <ArduinoJson.h>
#include <HardwareSerial.h>
#include <PubSubClient.h>
#include <WiFi.h>

#include "device_config.h"

namespace {

constexpr unsigned long MODEM_WAIT_TIMEOUT_MS = 30000;
constexpr unsigned long WIFI_CONNECT_TIMEOUT_MS = 30000;
constexpr unsigned long MODEM_RECOVERY_INTERVAL_MS = 30000;
constexpr unsigned long MODEM_RESPONSE_IDLE_MS = 120;
constexpr size_t MQTT_BUFFER_SIZE = 1024;
constexpr size_t SMS_QUEUE_CAPACITY = 8;
constexpr uint32_t MODEM_BAUD = 9600;
constexpr const char *LEGACY_MQTT_JOB_TOPIC = "fampesa/notifications/sms/jobs";
constexpr const char *LEGACY_MQTT_STATUS_TOPIC = "fampesa/notifications/sms/status";

HardwareSerial sim800(2);
WiFiClient wifiClient;
PubSubClient mqttClient(wifiClient);

struct SmsJob {
  String notificationId;
  String recipient;
  String message;
};

SmsJob smsQueue[SMS_QUEUE_CAPACITY];
size_t queueHead = 0;
size_t queueTail = 0;
size_t queueCount = 0;

bool modemReady = false;
unsigned long lastModemRecoveryAttemptMs = 0;
unsigned long lastHeartbeatPublishedMs = 0;

String backendJobTopic() {
  return String("sms/send/") + DEVICE_ID;
}

String backendResultTopic() {
  return String("sms/result/") + DEVICE_ID;
}

String backendHeartbeatTopic() {
  return String("device/status/") + DEVICE_ID;
}

void clearModemBuffer() {
  while (sim800.available()) {
    sim800.read();
  }
}

void setPowerKeyIdle() {
  // Keep idle HIGH, pulse LOW to toggle power on many SIM800 boards.
  digitalWrite(MODEM_PWRKEY_PIN, HIGH);
  pinMode(MODEM_PWRKEY_PIN, OUTPUT);
}

void kickstartModem() {
  setPowerKeyIdle();

  Serial.println(">> Ignition: Turning Key...");
  digitalWrite(MODEM_PWRKEY_PIN, LOW);
  delay(1500);
  digitalWrite(MODEM_PWRKEY_PIN, HIGH);
  delay(3000);
  Serial.println(">> Ignition Complete. Check Light.");
}

bool waitForModemResponse(const String &successToken,
                          const String &alternateSuccessToken,
                          const String &errorToken,
                          unsigned long timeoutMs,
                          String &rawResponse) {
  const unsigned long startTime = millis();
  unsigned long lastByteAtMs = startTime;
  bool sawTerminalToken = false;
  bool terminalWasSuccess = false;
  rawResponse = "";

  while (millis() - startTime < timeoutMs) {
    while (sim800.available()) {
      const char c = static_cast<char>(sim800.read());
      lastByteAtMs = millis();
      rawResponse += c;
      Serial.write(c);

      if (!sawTerminalToken) {
        if ((successToken.length() > 0 && rawResponse.indexOf(successToken) != -1) ||
            (alternateSuccessToken.length() > 0 && rawResponse.indexOf(alternateSuccessToken) != -1)) {
          sawTerminalToken = true;
          terminalWasSuccess = true;
        } else if (errorToken.length() > 0 && rawResponse.indexOf(errorToken) != -1) {
          sawTerminalToken = true;
          terminalWasSuccess = false;
        }
      }

      if (rawResponse.length() > 512) {
        rawResponse = rawResponse.substring(rawResponse.length() - 256);
      }
    }

    if (sawTerminalToken && (millis() - lastByteAtMs >= MODEM_RESPONSE_IDLE_MS)) {
      return terminalWasSuccess;
    }

    delay(10);
  }

  return sawTerminalToken ? terminalWasSuccess : false;
}

String summarizeModemResponse(const String &rawResponse) {
  String summary = rawResponse;
  summary.replace("\r", " ");
  summary.replace("\n", " ");

  while (summary.indexOf("  ") != -1) {
    summary.replace("  ", " ");
  }

  summary.trim();
  if (summary.length() == 0) {
    return "<empty>";
  }

  return summary;
}

bool sendATCommand(const String &command, const String &successToken, unsigned long timeoutMs, String &rawResponse) {
  clearModemBuffer();
  sim800.println(command);
  Serial.printf(">> %s\n", command.c_str());
  return waitForModemResponse(successToken, "", "ERROR", timeoutMs, rawResponse);
}

bool runDiagnosticCommand(const String &command, const String &successToken, unsigned long timeoutMs) {
  String rawResponse;
  const bool success = sendATCommand(command, successToken, timeoutMs, rawResponse);
  Serial.printf(">> Diagnostic %s => %s | %s\n",
                command.c_str(),
                success ? "OK" : "ERROR",
                summarizeModemResponse(rawResponse).c_str());
  return success;
}

bool isModemResponsive() {
  String raw;
  return sendATCommand("AT", "OK", 3000, raw);
}

void dumpModemDiagnostics(const char *reason) {
  Serial.printf(">> Diagnostic snapshot: %s\n", reason);
  runDiagnosticCommand("ATI", "OK", 3000);
  runDiagnosticCommand("AT+GMM", "OK", 3000);
  runDiagnosticCommand("AT+GCAP", "OK", 3000);
  runDiagnosticCommand("AT+CFUN?", "OK", 3000);
  runDiagnosticCommand("AT+CPIN?", "OK", 3000);
  runDiagnosticCommand("AT+CSQ", "OK", 3000);
  runDiagnosticCommand("AT+CREG?", "OK", 3000);
  runDiagnosticCommand("AT+CGREG?", "OK", 3000);
  runDiagnosticCommand("AT+CMGF=?", "OK", 3000);
}

void waitForModemReady() {
  const unsigned long startTime = millis();
  bool callReady = false;
  bool smsReady = false;
  String modemResponse;

  Serial.println(">> Waiting for 'Call Ready' and 'SMS Ready'...");
  while ((!callReady || !smsReady) && (millis() - startTime < MODEM_WAIT_TIMEOUT_MS)) {
    while (sim800.available()) {
      const char c = static_cast<char>(sim800.read());
      modemResponse += c;
      Serial.write(c);

      if (modemResponse.indexOf("Call Ready") != -1) {
        callReady = true;
      }
      if (modemResponse.indexOf("SMS Ready") != -1) {
        smsReady = true;
      }

      if (modemResponse.length() > 128) {
        modemResponse = modemResponse.substring(modemResponse.length() - 64);
      }
    }
    delay(10);
  }

  if (callReady && smsReady) {
    Serial.println(">> Modem is registered and SMS ready");
  } else {
    Serial.println(">> Timeout reached. Modem may not be fully registered.");
  }
}

bool initializeModem() {
  String raw;

  if (!sendATCommand("AT", "OK", 3000, raw)) {
    Serial.println(">> Modem did not respond to AT");
    return false;
  }

  sendATCommand("ATE0", "OK", 3000, raw);

  if (!sendATCommand("AT+CMEE=2", "OK", 3000, raw)) {
    Serial.printf(">> Warning: failed to enable verbose errors | %s\n", summarizeModemResponse(raw).c_str());
  }

  if (!sendATCommand("AT+CMGF=1", "OK", 3000, raw)) {
    Serial.printf(">> Failed to enable SMS text mode | %s\n", summarizeModemResponse(raw).c_str());
    dumpModemDiagnostics("AT+CMGF=1 failed");
    return false;
  }

  if (!sendATCommand("AT+CSCS=\"GSM\"", "OK", 3000, raw)) {
    Serial.printf(">> Failed to set GSM charset | %s\n", summarizeModemResponse(raw).c_str());
    dumpModemDiagnostics("AT+CSCS=\"GSM\" failed");
    return false;
  }

  Serial.println(">> Modem initialized successfully");
  return true;
}

bool bootOrAttachToModem() {
  Serial.println(">> Checking if modem is already alive...");
  if (isModemResponsive()) {
    Serial.println(">> Modem already on. Skipping ignition.");
    return initializeModem();
  }

  Serial.println(">> Modem not responding. Starting power sequence...");
  kickstartModem();
  waitForModemReady();
  return initializeModem();
}

void publishHeartbeat() {
  if (!mqttClient.connected()) {
    return;
  }

  JsonDocument doc;
  doc["status"] = modemReady ? "online" : "recovering";
  doc["signal"] = 0;
  doc["phone_number"] = "";
  doc["metadata"]["queue_depth"] = static_cast<int>(queueCount);
  doc["metadata"]["wifi_rssi"] = WiFi.RSSI();
  doc["metadata"]["modem_ready"] = modemReady;

  char payload[256];
  const size_t len = serializeJson(doc, payload, sizeof(payload));
  const String topic = backendHeartbeatTopic();
  mqttClient.publish(topic.c_str(), reinterpret_cast<const uint8_t *>(payload), len, false);
  lastHeartbeatPublishedMs = millis();
}

void publishStatus(const String &notificationId,
                   const String &recipient,
                   bool success,
                   const String &status,
                   const String &errorMessage) {
  JsonDocument doc;
  doc["notification_id"] = notificationId;
  doc["message_id"] = notificationId;
  doc["device_id"] = DEVICE_ID;
  doc["recipient"] = recipient;
  doc["success"] = success;
  doc["status"] = status;
  doc["provider"] = "sim800c";
  doc["provider_reference"] = "";

  if (errorMessage.length() > 0) {
    doc["error"] = errorMessage;
  }

  char payload[512];
  const size_t len = serializeJson(doc, payload, sizeof(payload));
  const bool publishedLegacy =
      mqttClient.publish(LEGACY_MQTT_STATUS_TOPIC, reinterpret_cast<const uint8_t *>(payload), len, false);
  const String resultTopic = backendResultTopic();
  const bool publishedBackend =
      mqttClient.publish(resultTopic.c_str(), reinterpret_cast<const uint8_t *>(payload), len, false);

  Serial.printf(">> MQTT status published legacy=%s backend=%s notification_id=%s status=%s\n",
                publishedLegacy ? "true" : "false",
                publishedBackend ? "true" : "false",
                notificationId.c_str(),
                status.c_str());
}

bool enqueueSmsJob(const SmsJob &job) {
  if (queueCount >= SMS_QUEUE_CAPACITY) {
    return false;
  }

  smsQueue[queueTail] = job;
  queueTail = (queueTail + 1) % SMS_QUEUE_CAPACITY;
  queueCount++;
  return true;
}

bool dequeueSmsJob(SmsJob &job) {
  if (queueCount == 0) {
    return false;
  }

  job = smsQueue[queueHead];
  queueHead = (queueHead + 1) % SMS_QUEUE_CAPACITY;
  queueCount--;
  return true;
}

void scanWiFi() {
  Serial.println(">> Scanning WiFi...");
  const int networkCount = WiFi.scanNetworks();

  if (networkCount == 0) {
    Serial.println(">> No networks found");
    return;
  }

  for (int i = 0; i < networkCount; ++i) {
    String ssid = WiFi.SSID(i);
    Serial.printf("%d: %s | RSSI=%d | CH=%d | ENC=%d\n",
                  i + 1,
                  ssid.length() > 0 ? ssid.c_str() : "<hidden>",
                  WiFi.RSSI(i),
                  WiFi.channel(i),
                  WiFi.encryptionType(i));
  }
}

void connectToWiFi() {
  if (WiFi.status() == WL_CONNECTED) {
    return;
  }

  WiFi.mode(WIFI_STA);
  WiFi.disconnect(true, true);
  delay(1000);

  scanWiFi();

  Serial.printf(">> Connecting to WiFi SSID=%s\n", WIFI_SSID);
  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);

  const unsigned long startTime = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - startTime < WIFI_CONNECT_TIMEOUT_MS) {
    delay(500);
    Serial.print(".");
  }
  Serial.println();

  if (WiFi.status() == WL_CONNECTED) {
    Serial.printf(">> WiFi connected. IP=%s\n", WiFi.localIP().toString().c_str());
  } else {
    Serial.printf(">> WiFi connection failed. Status=%d\n", WiFi.status());
  }
}

void mqttCallback(char *topic, byte *payload, unsigned int length) {
  Serial.printf(">> MQTT message topic=%s length=%u\n", topic, length);

  JsonDocument doc;
  const DeserializationError err = deserializeJson(doc, payload, length);
  if (err) {
    Serial.printf(">> Failed to parse MQTT payload: %s\n", err.c_str());
    return;
  }

  const String requestedDevice = String(static_cast<const char *>(doc["device_id"] | ""));
  if (requestedDevice.length() > 0 && requestedDevice != DEVICE_ID) {
    Serial.printf(">> Ignoring job for device=%s\n", requestedDevice.c_str());
    return;
  }

  const char *messageId = doc["message_id"] | "";
  if (messageId == nullptr || messageId[0] == '\0') {
    messageId = doc["notification_id"] | "";
  }
  const char *recipient = doc["recipient"] | "";
  if (recipient == nullptr || recipient[0] == '\0') {
    recipient = doc["to"] | "";
  }

  SmsJob job;
  job.notificationId = String(messageId);
  job.recipient = String(recipient);
  job.message = String(static_cast<const char *>(doc["message"] | ""));

  if (job.notificationId.length() == 0 || job.recipient.length() == 0 || job.message.length() == 0) {
    Serial.println(">> Ignoring invalid SMS job payload");
    return;
  }

  if (!enqueueSmsJob(job)) {
    Serial.println(">> SMS queue full. Reporting failure");
    publishStatus(job.notificationId, job.recipient, false, "FAILED", "device queue full");
    return;
  }

  Serial.printf(">> SMS job queued notification_id=%s recipient=%s pending=%u\n",
                job.notificationId.c_str(),
                job.recipient.c_str(),
                static_cast<unsigned>(queueCount));
}

void ensureMqttConnected() {
  if (mqttClient.connected()) {
    return;
  }

  while (!mqttClient.connected()) {
    Serial.printf(">> Connecting to MQTT broker %s:%u\n", MQTT_HOST, MQTT_PORT);

    if (mqttClient.connect(DEVICE_ID)) {
      Serial.println(">> MQTT connected");
      const String jobTopic = backendJobTopic();
      mqttClient.subscribe(jobTopic.c_str(), 1);
      mqttClient.subscribe(LEGACY_MQTT_JOB_TOPIC, 1);
      publishHeartbeat();
      return;
    }

    Serial.printf(">> MQTT connect failed rc=%d. Retrying...\n", mqttClient.state());
    delay(3000);
  }
}

bool sendSmsViaModem(const SmsJob &job, String &failureReason) {
  String raw;

  if (!sendATCommand("AT", "OK", 3000, raw)) {
    failureReason = "modem not responding";
    return false;
  }

  if (!sendATCommand("AT+CMGF=1", "OK", 3000, raw)) {
    failureReason = "text mode setup failed: " + summarizeModemResponse(raw);
    dumpModemDiagnostics("runtime AT+CMGF=1 failed");
    return false;
  }

  clearModemBuffer();

  const String command = "AT+CMGS=\"" + job.recipient + "\"";
  sim800.println(command);
  Serial.printf(">> %s\n", command.c_str());

  if (!waitForModemResponse(">", "", "ERROR", 10000, raw)) {
    failureReason = "modem did not accept SMS command";
    return false;
  }

  sim800.print(job.message);
  sim800.write(26); // Ctrl+Z
  Serial.println(">> SMS payload submitted");

  if (!waitForModemResponse("+CMGS:", "OK", "ERROR", 60000, raw)) {
    failureReason = "sms send failed or timed out";
    return false;
  }

  return true;
}

void tryRecoverModem() {
  const unsigned long now = millis();
  if (now - lastModemRecoveryAttemptMs < MODEM_RECOVERY_INTERVAL_MS) {
    return;
  }

  lastModemRecoveryAttemptMs = now;
  Serial.println(">> Attempting modem recovery...");
  modemReady = bootOrAttachToModem();
}

void processSmsQueue() {
  if (!modemReady) {
    tryRecoverModem();
    return;
  }

  if (queueCount == 0) {
    return;
  }

  SmsJob job;
  if (!dequeueSmsJob(job)) {
    return;
  }

  String failureReason;
  const bool success = sendSmsViaModem(job, failureReason);

  if (!success) {
    modemReady = false;
  }

  publishStatus(job.notificationId,
                job.recipient,
                success,
                success ? "SENT" : "FAILED",
                failureReason);
}

} // namespace

void setup() {
  Serial.begin(115200);
  delay(2000);

  Serial.printf(">> Booting firmware for %s\n", BOARD_NAME);
  Serial.printf(">> SIM800C wiring TX=%d RX=%d PWRKEY=%d\n", MODEM_TX_PIN, MODEM_RX_PIN, MODEM_PWRKEY_PIN);

  setPowerKeyIdle();
  delay(500);

  sim800.begin(MODEM_BAUD, SERIAL_8N1, MODEM_RX_PIN, MODEM_TX_PIN);
  delay(1000);

  modemReady = bootOrAttachToModem();

  connectToWiFi();

  mqttClient.setServer(MQTT_HOST, MQTT_PORT);
  mqttClient.setBufferSize(MQTT_BUFFER_SIZE);
  mqttClient.setCallback(mqttCallback);

  if (WiFi.status() == WL_CONNECTED) {
    ensureMqttConnected();
  }
}

void loop() {
  if (WiFi.status() != WL_CONNECTED) {
    connectToWiFi();
    delay(50);
    return;
  }

  ensureMqttConnected();
  mqttClient.loop();
  if (millis() - lastHeartbeatPublishedMs >= HEARTBEAT_INTERVAL_MS) {
    publishHeartbeat();
  }
  processSmsQueue();
  delay(50);
}
