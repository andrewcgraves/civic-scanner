export const routes = {
  agencies: "/agencies",
  agency: (slug: string): string => `/agencies/${encodeURIComponent(slug)}`,
  agencyFeed: (slug: string): string => `${routes.agency(slug)}/feed.xml`,
  meeting: (id: string): string => `/meetings/${encodeURIComponent(id)}`,
  submitAgency: "/submit-agency",
  agencySubmissions: "/admin/agency-submissions",
  dashboard: "/dashboard",
  subscriptions: "/dashboard/subscriptions",
  newSubscription: "/dashboard/subscriptions/new",
  subscription: (id: string): string =>
    `/dashboard/subscriptions/${encodeURIComponent(id)}`,
  editSubscription: (id: string): string => `${routes.subscription(id)}/edit`,
  billing: "/billing",
  signIn: (returnTo: string): string =>
    `/auth/sign-in?returnTo=${encodeURIComponent(returnTo)}`,
} as const;
