import { useState } from "react";

import { CopyButton } from "./CopyButton";

type PublishedSDK = {
  id: "nodejs" | "python" | "go";
  label: string;
  version: string;
  availability: string;
  install: string;
  summary: string;
  primaryLink: {
    label: string;
    href: string;
  };
  secondaryLink?: {
    label: string;
    href: string;
  };
};

type ExampleContext = {
  apiKeyPlaceholder: string;
  sampleRecipient: string;
  sampleMessage: string;
  correlationId: string;
};

type SdkGuidesCardProps = {
  title: string;
  intro: string;
};

type SdkExampleTabsCardProps = {
  title: string;
  intro: string;
  exampleContext: ExampleContext;
};

const publishedSDKs: PublishedSDK[] = [
  {
    id: "nodejs",
    label: "Node.js",
    version: "0.1.0",
    availability: "npm live",
    install: "npm install @bafredo/devsms",
    summary:
      "Use the official Node client when your backend or worker already runs on modern Node and wants the shortest path from API key to queued message.",
    primaryLink: {
      label: "npm package",
      href: "https://www.npmjs.com/package/@bafredo/devsms",
    },
    secondaryLink: {
      label: "GitHub repo",
      href: "https://github.com/Bafredo/devsms-node",
    },
  },
  {
    id: "python",
    label: "Python",
    version: "0.1.0",
    availability: "PyPI live",
    install: "pip install bafredo-devsms",
    summary:
      "Use the Python package for Django, Flask, FastAPI, Celery, and script-driven workflows that need one small send client without extra dependencies.",
    primaryLink: {
      label: "PyPI package",
      href: "https://pypi.org/project/bafredo-devsms/",
    },
    secondaryLink: {
      label: "GitHub repo",
      href: "https://github.com/Bafredo/devsms-python",
    },
  },
  {
    id: "go",
    label: "Go",
    version: "0.1.0",
    availability: "Go module live",
    install: "go get github.com/Bafredo/devsms-go@v0.1.0",
    summary:
      "Use the Go module for services that already standardize on context-aware request flows and want a small typed client around the send endpoint.",
    primaryLink: {
      label: "GitHub repo",
      href: "https://github.com/Bafredo/devsms-go",
    },
  },
];

function buildNodeExample(context: ExampleContext) {
  return `import { DevSMSClient } from "@bafredo/devsms";

const client = new DevSMSClient(process.env.DEVSMS_API_KEY ?? "${context.apiKeyPlaceholder}");

const queuedMessage = await client.send({
  to: "${context.sampleRecipient}",
  message: "${context.sampleMessage}",
  correlationId: "${context.correlationId}",
});

console.log(queuedMessage.messageId, queuedMessage.status);`;
}

function buildPythonExample(context: ExampleContext) {
  return `from devsms import DevSMSClient

client = DevSMSClient(api_key="${context.apiKeyPlaceholder}")

queued_message = client.send(
    to="${context.sampleRecipient}",
    message="${context.sampleMessage}",
    correlation_id="${context.correlationId}",
)

print(queued_message.message_id, queued_message.status)`;
}

function buildGoExample(context: ExampleContext) {
  return `package main

import (
    "context"
    "fmt"
    "log"

    devsms "github.com/Bafredo/devsms-go"
)

func main() {
    client, err := devsms.New("${context.apiKeyPlaceholder}", nil)
    if err != nil {
        log.Fatal(err)
    }

    queuedMessage, err := client.Send(context.Background(), devsms.SendRequest{
        To:            "${context.sampleRecipient}",
        Message:       "${context.sampleMessage}",
        CorrelationID: "${context.correlationId}",
    })
    if err != nil {
        log.Fatal(err)
    }

    fmt.Println(queuedMessage.MessageID, queuedMessage.Status)
}`;
}

function sdkExample(language: PublishedSDK["id"], context: ExampleContext) {
  switch (language) {
    case "nodejs":
      return buildNodeExample(context);
    case "python":
      return buildPythonExample(context);
    case "go":
      return buildGoExample(context);
  }
}

function sdkGuide(language: PublishedSDK["id"]) {
  switch (language) {
    case "nodejs":
      return "Initialize with one API key and call send() for outbound SMS. Status tracking still comes from polling /v1/messages or the MQTT events topic.";
    case "python":
      return "Initialize the client with api_key and call send(). Keep using polling or app events for delivery-state follow-up until SDK state helpers land.";
    case "go":
      return "Create the client once, pass context into Send, and keep delivery-state follow-up on the message listing or MQTT events path for now.";
  }
}

export function SdkGuidesCard({ title, intro }: SdkGuidesCardProps) {
  return (
    <div className="docs-card sdk-docs-card">
      <div>
        <strong>{title}</strong>
        <p>{intro}</p>
      </div>
      <div className="sdk-guide-grid">
        {publishedSDKs.map((sdk) => (
          <article className="sdk-guide-card" key={sdk.id}>
            <div className="sdk-guide-card__header">
              <div>
                <strong>{sdk.label}</strong>
                <p>{sdk.summary}</p>
              </div>
              <span className="status-chip status-chip--muted">
                {sdk.availability}
              </span>
            </div>
            <div className="sdk-guide-card__meta">
              <span>Version {sdk.version}</span>
              <span>Init + send only</span>
            </div>
            <div className="secret-inline secret-inline--compact">
              <code>{sdk.install}</code>
              <CopyButton value={sdk.install} label="Copy install" />
            </div>
            <p>{sdkGuide(sdk.id)}</p>
            <div className="sdk-guide-links">
              <a
                className="ghost-button"
                href={sdk.primaryLink.href}
                rel="noreferrer"
                target="_blank"
              >
                {sdk.primaryLink.label}
              </a>
              {sdk.secondaryLink ? (
                <a
                  className="ghost-button"
                  href={sdk.secondaryLink.href}
                  rel="noreferrer"
                  target="_blank"
                >
                  {sdk.secondaryLink.label}
                </a>
              ) : null}
            </div>
          </article>
        ))}
      </div>
    </div>
  );
}

export function SdkExampleTabsCard({
  title,
  intro,
  exampleContext,
}: SdkExampleTabsCardProps) {
  const [activeSDK, setActiveSDK] = useState<PublishedSDK["id"]>("nodejs");
  const activeGuide =
    publishedSDKs.find((sdk) => sdk.id === activeSDK) ?? publishedSDKs[0];
  const activeExample = sdkExample(activeSDK, exampleContext);

  return (
    <div className="docs-card sdk-docs-card">
      <div>
        <strong>{title}</strong>
        <p>{intro}</p>
      </div>
      <nav
        className="tab-strip tab-strip--subtle sdk-tab-strip"
        aria-label="SDK language examples"
      >
        {publishedSDKs.map((sdk) => (
          <button
            className={
              activeSDK === sdk.id ? "tab-link tab-link--active" : "tab-link"
            }
            key={sdk.id}
            onClick={() => setActiveSDK(sdk.id)}
            type="button"
          >
            {sdk.label}
          </button>
        ))}
      </nav>
      <div className="sdk-example-meta">
        <div className="secret-inline secret-inline--compact">
          <code>{activeGuide.install}</code>
          <CopyButton value={activeGuide.install} label="Copy install" />
        </div>
        <p>{sdkGuide(activeGuide.id)}</p>
      </div>
      <pre className="code-block">
        <code>{activeExample}</code>
      </pre>
    </div>
  );
}
