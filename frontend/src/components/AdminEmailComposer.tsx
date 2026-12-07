import type { AdminEmailComposer as AdminEmailComposerValue } from "../types";

type AdminEmailComposerFormProps = {
  value: AdminEmailComposerValue;
  onChange: (next: AdminEmailComposerValue) => void;
};

export function createEmptyAdminEmailComposer(
  template = "custom",
): AdminEmailComposerValue {
  return {
    template,
    subject: "",
    body: "",
    data: {},
  };
}

export function AdminEmailComposerForm({
  value,
  onChange,
}: AdminEmailComposerFormProps) {
  const template = value.template || "custom";

  function updateField<Key extends keyof AdminEmailComposerValue>(
    key: Key,
    nextValue: AdminEmailComposerValue[Key],
  ) {
    onChange({
      ...value,
      [key]: nextValue,
    });
  }

  function updateData(key: string, nextValue: string) {
    onChange({
      ...value,
      data: {
        ...value.data,
        [key]: nextValue,
      },
    });
  }

  function handleTemplateChange(nextTemplate: string) {
    onChange(createEmptyAdminEmailComposer(nextTemplate));
  }

  return (
    <div className="form-grid">
      <label>
        Message type
        <select
          onChange={(event) => handleTemplateChange(event.target.value)}
          value={template}
        >
          <option value="custom">Custom message</option>
          <option value="account_deactivation">Account deactivation notice</option>
          <option value="coupon_award">Coupon award email</option>
        </select>
      </label>

      {template === "custom" ? (
        <>
          <label>
            Subject
            <input
              onChange={(event) => updateField("subject", event.target.value)}
              placeholder="Important update from DevSMS"
              value={value.subject}
            />
          </label>
          <label>
            Message body
            <textarea
              onChange={(event) => updateField("body", event.target.value)}
              placeholder="Write the email body here."
              rows={7}
              value={value.body}
            />
          </label>
          <label>
            CTA label (optional)
            <input
              onChange={(event) => updateData("cta_label", event.target.value)}
              placeholder="Open dashboard"
              value={value.data.cta_label ?? ""}
            />
          </label>
          <label>
            CTA URL (optional)
            <input
              onChange={(event) => updateData("cta_url", event.target.value)}
              placeholder="https://devtext.site/dashboard"
              value={value.data.cta_url ?? ""}
            />
          </label>
        </>
      ) : null}

      {template === "account_deactivation" ? (
        <>
          <p className="section-copy">
            Use this template when you need a structured notice for suspension,
            deactivation, or restricted-access outreach.
          </p>
          <label>
            Subject override (optional)
            <input
              onChange={(event) => updateField("subject", event.target.value)}
              placeholder="Important update about your DevSMS account"
              value={value.subject}
            />
          </label>
          <label>
            Reason
            <textarea
              onChange={(event) => updateData("reason", event.target.value)}
              placeholder="Explain the reason for the account action."
              rows={4}
              value={value.data.reason ?? ""}
            />
          </label>
          <label>
            Effective date
            <input
              onChange={(event) =>
                updateData("effective_date", event.target.value)
              }
              placeholder="2026-04-05 18:00 EAT"
              value={value.data.effective_date ?? ""}
            />
          </label>
          <label>
            Next steps
            <textarea
              onChange={(event) => updateData("next_steps", event.target.value)}
              placeholder="Tell the user what they should do next."
              rows={4}
              value={value.data.next_steps ?? ""}
            />
          </label>
          <label>
            Support email
            <input
              onChange={(event) => updateData("support_email", event.target.value)}
              placeholder="info@devtext.site"
              value={value.data.support_email ?? ""}
            />
          </label>
          <label>
            Support URL
            <input
              onChange={(event) => updateData("support_url", event.target.value)}
              placeholder="https://devtext.site/support"
              value={value.data.support_url ?? ""}
            />
          </label>
        </>
      ) : null}

      {template === "coupon_award" ? (
        <>
          <p className="section-copy">
            Use this template to award onboarding credits, retention coupons,
            or one-off campaign grants.
          </p>
          <label>
            Subject override (optional)
            <input
              onChange={(event) => updateField("subject", event.target.value)}
              placeholder="You have received a DevSMS coupon"
              value={value.subject}
            />
          </label>
          <label>
            Coupon name
            <input
              onChange={(event) => updateData("coupon_name", event.target.value)}
              placeholder="Launch reward"
              value={value.data.coupon_name ?? ""}
            />
          </label>
          <label>
            Coupon code
            <input
              onChange={(event) => updateData("coupon_code", event.target.value)}
              placeholder="CPN-ABCD-EF12-3456"
              value={value.data.coupon_code ?? ""}
            />
          </label>
          <label>
            Coupon URL
            <input
              onChange={(event) => updateData("coupon_url", event.target.value)}
              placeholder="https://devtext.site/coupon/token-123"
              value={value.data.coupon_url ?? ""}
            />
          </label>
          <label>
            Expires on
            <input
              onChange={(event) => updateData("expires_on", event.target.value)}
              placeholder="2026-04-30"
              value={value.data.expires_on ?? ""}
            />
          </label>
          <label>
            Note
            <textarea
              onChange={(event) => updateData("note", event.target.value)}
              placeholder="Add context about what the coupon unlocks."
              rows={4}
              value={value.data.note ?? ""}
            />
          </label>
        </>
      ) : null}
    </div>
  );
}
