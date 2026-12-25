// Shapes the backend sends and accepts, named after the Go types they come
// from (service/kernel/touch, service/db/configure). Fields the redo does
// not read are left out on purpose; a widening is a one-line change here.

export type TouchType = "server" | "subscription" | "subscriptionServer";

/** configure.Which — how the backend addresses one node or subscription. */
export interface Which {
  _type: TouchType;
  id: number;
  /** subscription index, only for subscriptionServer */
  sub?: number;
  pingLatency?: string;
  /** one-off throughput probe result, never persisted */
  speed?: string;
  Link?: string;
  outbound?: string;
  /** in a touch's connectedServer: the member its group routes through alone */
  selected?: boolean;
}

/** touch.Server; `sub` and `connected` are the page's own marks on a row */
export interface TouchServer {
  id: number;
  _type: TouchType;
  name: string;
  address: string;
  net: string;
  pingLatency: string;
  /** last throughput probe result, absent until a speed test runs */
  speed?: string;
  sub?: number;
  connected?: boolean;
}

/** touch.Subscription */
export interface TouchSubscription {
  id: number;
  _type: TouchType;
  remarks?: string;
  profileTitle?: string;
  host: string;
  address: string;
  status: string;
  info: string;
  servers: TouchServer[];
  autoSelect: boolean;
  updateMode?: "disabled" | "on_start" | "at_interval" | "interval_failsafe";
  updateIntervalMinutes?: number;
  failureIntervalMinutes?: number;
  allowDirectRecovery?: boolean;
  nodeDns?: string;
}

/** touch.Touch */
export interface Touch {
  servers: TouchServer[];
  subscriptions: TouchSubscription[];
  connectedServer: Which[] | null;
}

/** GET /touch */
export interface TouchResponse {
  running: boolean;
  networkPaused: boolean;
  touch: Touch;
}

/** GET /version */
export interface VersionResponse {
  version: string;
  /** 0 or 1: the backend sends its lite flag as a number */
  lite: number;
  hasAccounts: boolean;
  variant?: string;
  os?: string;
  /**
   * The fields below answer "which privilege and which core does this host
   * have"; an unauthenticated caller gets the small answer and they are
   * absent until a session exists.
   */
  foundNew?: boolean;
  remoteVersion?: string;
  serviceValid?: boolean;
  v5?: boolean;
  loadBalanceValid?: boolean;
  /** the core binary's version; empty when it could not be asked */
  coreVersion?: string;
  isRoot?: boolean;
  tunSupported?: boolean;
  coreVersionValid?: boolean;
  coreVersionErr?: string;
  lastKernelExit?: unknown;
  docker?: boolean;
}

/** configure.DnsMode — whether the DNS module runs, and whether the system's queries reach it */
export type DnsMode = "off" | "service" | "hijack";

/** configure.DnsFallbackMode — when the public DNS fallback may be queried */
export type DnsFallbackMode = "system" | "system+public";

/** configure.Setting — kept as the backend's own keys; the settings dialog owns the full list. */
export type Setting = Record<string, unknown> & {
  transparent: string;
  transparentType: string;
  pacMode: string;
  logLevel: string;
  /** the client's confirmation for a changed TUN script; not stored */
  tunScriptAcknowledged?: boolean;
  /**
   * the mode as the wire carries it: a value this build does not know is
   * resolved, never trusted, and dnsHijack carries the decision when a
   * service predates the mode
   */
  dnsMode?: string;
  /**
   * the fallback mode as the wire carries it: a value this build does not
   * know is resolved fail-closed to "system", while a missing or empty value
   * is the compatibility default "system+public"
   */
  dnsFallbackMode?: string;
  dnsHijack?: string;
};

/** GET /setting */
export interface SettingResponse {
  setting: Setting;
  localBlocklistVersion: string;
  localGeositeVersion: string;
}

/** configure.Ports */
export interface Ports {
  socks5: number;
  http: number;
  socks5WithPac: number;
  httpWithPac: number;
  vmess: number;
  vmessLink?: string;
  api: { port: number; services: string[] };
}

/** configure.CustomInbound */
export interface CustomInbound {
  tag: string;
  protocol: "socks" | "http";
  port: number;
  outbound: string;
  outboundType: "direct" | "routingA" | string;
  routingARules: string;
  username: string;
  password: string;
}

export interface DnsRule {
  server: string;
  domains: string;
  outbound: string;
  // matchers the DNS module reads and only the API sets; kept on save
  [extra: string]: unknown;
}

export interface DnsRulesResponse {
  rules?: Partial<DnsRule>[] | null;
}

/** a named rule set behind a rule source, as the index describes it */
export interface RoutingSourceItem {
  remarks: string;
  url: string;
  domainStrategy: string;
}

/** the configured rule source: a URL, the version it last served, and the set in use */
export interface RoutingSource {
  url: string;
  version: string;
  remarks: string;
  /** only a routing source names one; a DNS source does not */
  domainStrategy?: string;
  /** absent when the index could not be read; that is not an error */
  items?: RoutingSourceItem[] | null;
}

/** what an import reports back */
export interface RuleSourceResult {
  url: string;
  version: string;
  remarks?: string;
  alreadyUpToDate: boolean;
}

/** The WebSocket frames on /api/message: the ones the interface reads, and any other the backend may add. */
export interface RunningStateMessage {
  type: "running_state";
  body: { running: boolean; networkPaused?: boolean };
}
/** kernel/v2ray OutboundStatus: what the core's observatory saw of one connected node */
export interface OutboundStatus {
  alive: boolean;
  delay: number;
  outbound_tag: string;
  which: Which;
  last_seen_time: number;
  last_try_time: number;
}
export interface ObservatoryMessage {
  type: "observatory";
  body: { outboundName: string; outboundStatus: OutboundStatus[] };
}
export interface TrafficMessage {
  type: "traffic";
  body: {
    up: number;
    down: number;
    upTotal: number;
    downTotal: number;
  };
}
export type WsMessage = { type: string; body?: unknown };

/** one command-line flag of the service, from GET params */
export interface Param {
  flag: string;
  short: string;
  env: string;
  default: string;
  desc: string;
}

// ---- geo category picker -------------------------------------------------
export type GeoKind = "site" | "ip";

export interface GeoAsset {
  name: string;
  kind: GeoKind;
  available: boolean;
  size?: number;
  mtime?: string;
  tags?: number;
  entries?: number;
  errorCode?: string;
}

export interface GeoAssetsResponse {
  assets: GeoAsset[];
}

export interface GeoTag {
  name: string;
  count: number;
  attrs?: string[];
  attrCounts?: Record<string, number>;
}

export interface GeoTagsResponse {
  file: string;
  kind: GeoKind;
  total: number;
  offset: number;
  limit: number;
  tags: GeoTag[];
}

export interface GeoEntry {
  value: string;
  type?: "plain" | "regex" | "domain" | "full" | "cidr" | string;
  attrs?: string[];
}

export interface GeoTagResponse {
  file: string;
  kind: GeoKind;
  tag: string;
  count: number;
  filteredCount: number;
  attrs?: Record<string, number>;
  offset: number;
  limit: number;
  entries: GeoEntry[];
}

export interface GeoOccurrence {
  tag: string;
  type?: string;
  attrs?: string[];
}

export interface GeoDomainMatch {
  domain: string;
  occurrences: GeoOccurrence[];
}

export interface GeoDomainsResponse {
  file: string;
  kind: GeoKind;
  q: string;
  total: number;
  offset: number;
  limit: number;
  matches: GeoDomainMatch[];
}

export interface GeoSelectionItem {
  kind: GeoKind;
  file: string;
  tag: string;
  attrs: string[];
  expression: string;
}

export interface GeoSelection extends GeoSelectionItem {
  /** Every picked category in order when more than one was selected. */
  selections?: GeoSelectionItem[];
}
