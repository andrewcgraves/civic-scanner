import { LinkArrow } from "@/components/ui/link-arrow";
import { STANDALONE_LINK_CLASS } from "@/components/ui/link-styles";
import { buttonClass } from "@/components/ui/button";
import Link from "next/link";

import { Section } from "@/components/ui/section";
import { routes } from "@/lib/routes";

export function TemplateSummary({
  id,
  agencyName,
  template,
}: {
  id: string;
  agencyName: string;
  template: string;
}) {
  return (
    <Section
      title="Template"
      description="Each webhook's body is this JSON object, with its placeholders filled in from the event."
      actions={
        <Link
          href={`${routes.editSubscription(id)}#template`}
          aria-label={`Edit the template for ${agencyName}`}
          className={STANDALONE_LINK_CLASS}
        >
          Edit the template
          <LinkArrow />
        </Link>
      }
    >
      <details open className="group">
        <summary className={buttonClass("row")}>
          <span className="group-open:hidden">Show the template</span>
          <span className="hidden group-open:inline">Hide the template</span>
        </summary>
        <pre className="mt-2 overflow-x-auto rounded-(--radius-field) border border-border bg-surface p-4 t-small font-mono leading-relaxed">
          {template}
        </pre>
      </details>
    </Section>
  );
}
