import { MeetingTime } from "@/components/ui/date-time";
import { isWebUrl } from "@/components/ui/external-link";
import { ExternalLinkCard } from "@/components/ui/link-card";
import type { MeetingDetail } from "@/lib/api/client";

function hostnameOf(url: string): string {
  return new URL(url).hostname.replace(/^www\./, "");
}

export function MeetingLinks({ meeting }: { meeting: MeetingDetail }) {
  const { agenda, sourceUrl, agency } = meeting;
  const agendaUrl = agenda?.documentUrl;
  if (!isWebUrl(agendaUrl) && !isWebUrl(sourceUrl)) {
    return null;
  }
  return (
    <div className="mb-10 grid gap-4 sm:grid-cols-2">
      {agenda === null || !isWebUrl(agendaUrl) ? null : (
        <ExternalLinkCard
          href={agendaUrl}
          label={
            agenda.version > 1
              ? `Agenda, version ${String(agenda.version)}`
              : "Agenda"
          }
          title="Read the original agenda"
          meta={
            <>
              Found on <MeetingTime value={agenda.foundAt} />
            </>
          }
        />
      )}
      {!isWebUrl(sourceUrl) ? null : (
        <ExternalLinkCard
          href={sourceUrl}
          label="Meeting page"
          title={`View this meeting on ${agency.name}'s site`}
          meta={hostnameOf(sourceUrl)}
        />
      )}
    </div>
  );
}
