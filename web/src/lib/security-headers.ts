import { apiBaseUrl } from "./api/config";
import { readPostHogProject } from "./posthog/config";

export interface Header {
  key: string;
  value: string;
}

const AUDIO_STORE = "https://*.t3.storageapi.dev";

const LOCAL_AUDIO_STORES = ["http://127.0.0.1:*", "http://localhost:*"];

function originOf(url: string): string[] {
  return URL.canParse(url) ? [new URL(url).origin] : [];
}

function analyticsOrigins(): string[] {
  const project = readPostHogProject();
  return project === undefined ? [] : originOf(project.host);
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
    "media-src": [
      "'self'",
      ...originOf(apiBaseUrl),
      AUDIO_STORE,
      ...(development ? LOCAL_AUDIO_STORES : []),
    ],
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
