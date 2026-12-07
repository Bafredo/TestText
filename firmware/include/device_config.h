#pragma once

// Fill these values before flashing the firmware.
static constexpr char WIFI_SSID[] = "YOUR_WIFI_SSID";
static constexpr char WIFI_PASSWORD[] = "YOUR_WIFI_PASSWORD";
static constexpr char MQTT_HOST[] = "YOUR_MQTT_HOST";
static constexpr uint16_t MQTT_PORT = 1883;
static constexpr char DEVICE_ID[] = "node-2";

// Board-specific defaults. Both supported ESP32 boards use Serial2 for SIM800C.
#if defined(DEVICE_BOARD_LOLIN32_LITE)
static constexpr char BOARD_NAME[] = "Wemos LOLIN32 Lite";
static constexpr int MODEM_RX_PIN = 16;
static constexpr int MODEM_TX_PIN = 17;
static constexpr int MODEM_PWRKEY_PIN = 4;
#elif defined(DEVICE_BOARD_ESP32_WROOM_DEVKIT)
static constexpr char BOARD_NAME[] = "ESP32-WROOM DevKit";
static constexpr int MODEM_RX_PIN = 16;
static constexpr int MODEM_TX_PIN = 17;
static constexpr int MODEM_PWRKEY_PIN = 4;
#else
#error "Unsupported firmware board. Build with a PlatformIO env that defines a DEVICE_BOARD_* flag."
#endif

static constexpr unsigned long HEARTBEAT_INTERVAL_MS = 30000;
