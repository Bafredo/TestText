async function sendSMS() {
  const response = await fetch("https://devtext.site/v1/sms/send", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-API-Key": process.env.DEVSMS_API_KEY || "YOUR_API_KEY",
    },
    body: JSON.stringify({
      to: process.env.DEVSMS_TEST_PHONE || "+254700000000",
      message: "New From DevText - Freddy",
      correlation_id: "Demo",
    }),
  });
  console.log(`HTTP ${response.status} ${response.statusText}`);
  const data = await response.json();
  console.log(data);
}

sendSMS().catch((error) => {
  console.error("Failed to send SMS:", error);
  process.exitCode = 1;
});
