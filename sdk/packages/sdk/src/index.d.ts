// SPDX-License-Identifier: Apache-2.0
import type { IndexEntry, FollowingFile, WebhookEvent, ProjectionConfirmation } from './formats';
export type { IndexEntry, FollowingFile, WebhookEvent, WebhookObject, ProjectionConfirmation, Attestation } from './formats';

export interface PostSummary {
  title: string;
  published: string;
  path: string;
  source: string;
  url: string;
  version: string;
  license: Record<string, string> | null;
  /** The post's address: its author's own path (/writing/my-post) or /posts/<date>/<slug>.html. */
  pagePath: string;
  /** Source paths the post had before its author moved it, oldest first. */
  previous: string[];
}
export interface Post extends PostSummary {
  type: string;
  frontmatter: Record<string, any>;
  markdown: string;
  raw: string;
}
export interface PolisOptions {
  site: string;
  display?: string;
  fetch?: typeof fetch;
  discovery?: string;
  hooks?: {
    transformPost?: (post: Post) => Post | Promise<Post>;
    resolveImage?: (src: string, post: Post) => string;
    /** Default: a link in a post to another of the site's posts goes to the same path on your website; every other link to the site (its feed, its terms, its app, a comment) stays on the site, where those pages are. */
    resolveLink?: (href: string, post: Post) => string;
    /** Your website's own path for a post, from its address. Default: the same path. */
    resolvePath?: (pagePath: string, post: PostSummary) => string;
  };
  /** route() at a post's address when resolvePath maps it elsewhere: 'redirect' (default, 308) or 'serve'. */
  fallback?: 'redirect' | 'serve';
}
export type RouteAnswer =
  | { status: 200; post: PostSummary; canonical: string }
  | { status: 308; location: string };
export interface Polis {
  site: string;
  getPosts(): Promise<PostSummary[]>;
  /** Everything the site publishes, from its index, newest first, grouped by type. */
  getIndex(): Promise<ContentTree>;
  /** Walk the content tree; nothing is read until a node is loaded. */
  walk(opts?: { types?: string[] }): AsyncGenerator<Entry & { load(): Promise<any> }>;
  /** An entry's full content: a post, a comment, or the parsed JSON. */
  load(entry: Entry): Promise<any>;
  /** One of the site's own comments, from its signed source. */
  getComment(ref: Entry | string): Promise<Post & { inReplyTo: string; rootPost: string }>;
  /** The site's tags, each with the addresses it was put on. */
  getTags(): Promise<{ tag: string; targets: { uri: string; added: string }[] }[]>;
  /** The same reader on another polis site. */
  at(otherSite: string): Polis;
  getPost(ref: PostSummary | string): Promise<Post>;
  /** Every comment on a post, asked for by its signed source (a string: give the source). */
  getComments(post: PostSummary | Post | string): Promise<any[]>;
  getProfile(): Promise<Record<string, any>>;
  getFollowing(): Promise<FollowingFile['following']>;
  getLatest(opts?: { sentence?: string }): Promise<any>;
  /** The post's own terms in plain words, with the full terms' address to link; null when it carries no licence. */
  licenseTerms(post: Post): { summary: string; url: string; profile: string } | null;
  /** The same as one line of plain text; '' when it carries no licence. */
  licenseNotice(post: Post): string;
  renderType(type: string, fn: (post: Post) => any): void;
  render(post: Post): any;
  projectionFile(opts?: { posts?: string }): string;
  displayURL(sourceURL: string): string | null;
  /** Your website's path for a post: its address, through resolvePath. */
  websitePath(post: PostSummary): string;
  /** What a catch-all route answers for a request path: the post, a 308, or null (404). */
  route(requestPath: string): Promise<RouteAnswer | null>;
}
export function createPolis(options: PolisOptions): Polis;
export function parseFrontmatter(text: string): { frontmatter: Record<string, any>; body: string };
export function verifyWebhook(rawBody: string, signatureHeader: string | null, secret: string, opts?: { now?: number; tolerance?: number }): Promise<boolean>;
export function signWebhook(secret: string, rawBody: string, nowMs?: number): Promise<string>;
export function handleWebhook(args: {
  rawBody: string; signature: string | null; secret: string;
  hooks: { onPublish?: (e: WebhookEvent) => any; onUpdate?: (e: WebhookEvent) => any; onUnpublish?: (e: WebhookEvent) => any; onPing?: (e: WebhookEvent) => any };
  seen?: (id: string) => boolean | Promise<boolean>; now?: number;
}): Promise<{ status: number; event?: WebhookEvent; run?: () => Promise<void> }>;
export const EVENT_HOOKS: Record<string, 'onPublish' | 'onUpdate' | 'onUnpublish' | 'onPing'>;
export function projectionFile(...entries: Array<string | { site: string; posts?: string } | { posts: string }>): string;
export const PROJECTION_PATH: '/.well-known/polis-projection';
/** The rel="me" link your pages carry to the polis site they display. */
export function relMe(site: string): { rel: 'me'; href: string };
export const social: any;
export const WIDGET_VERSION: string;
export const WIDGET_INTEGRITY: string;
export const WIDGET_ORIGIN: string;
export type { ProjectionConfirmation as Confirmation };

/** One line of a site's index: anything it publishes. */
export interface Entry {
  type: 'post' | 'comment' | 'tag' | 'attestation' | (string & {});
  title: string;
  published: string;
  path: string;
  source: string;
  /** Its page on the polis site (posts and comments; "" otherwise). */
  url: string;
  version: string;
  license: Record<string, string> | null;
  /** A comment's: the post it replies to. */
  inReplyTo?: string;
  /** A post's address (see PostSummary.pagePath). */
  pagePath?: string;
  /** A post's earlier source paths. */
  previous?: string[];
}

export interface ContentTree {
  site: string;
  all: Entry[];
  byType: Record<string, Entry[]>;
  posts: Entry[];
  comments: Entry[];
  tags: Entry[];
  attestations: Entry[];
}
