import type { NextConfig } from "next";

import { securityHeaders } from "./src/lib/security-headers";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  headers: () =>
    Promise.resolve([{ source: "/:path*", headers: securityHeaders() }]),
};

export default nextConfig;
