import { readPostHogProject } from "./posthog/config";

export interface Header {
  key: string;
  value: string;
}

function analyticsOrigins(): string[] {
  const project = readPostHogProject();
  if (project === undefined || !URL.canParse(project.host)) {
    return [];
  }
  return [new URL(project.host).origin];
}

export function contentSecurityPolicy(development: boolean): string {
  const directives: Record<string, readonly string[]> = {
    "default-src": ["'self'"],
    "script-src": [
      "'self'",
      "'unsafe-inline'",
      ...(development ? ["'unsafe-eval'"] : []),
    ],
    "style-src": ["'self'", "'unsafe-inline'"],
    "img-src": ["'self'"],
    "font-src": ["'self'"],
    "connect-src": ["'self'", ...analyticsOrigins()],
    "object-src": ["'none'"],
    "base-uri": ["'self'"],
    "frame-ancestors": ["'none'"],
  };
  return Object.entries(directives)
    .map(([name, sources]) => [name, ...sources].join(" "))
    .join("; ");
}

export function securityHeaders(development: boolean): Header[] {
  return [
    {
      key: "Content-Security-Policy",
      value: contentSecurityPolicy(development),
    },
    { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
    {
      key: "Permissions-Policy",
      value:
        "camera=(), microphone=(), geolocation=(), payment=(), usb=(), browsing-topics=()",
    },
  ];
}
